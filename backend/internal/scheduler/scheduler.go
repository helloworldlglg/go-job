package scheduler

import (
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/qingfang/go-job/backend/internal/config"
	"github.com/qingfang/go-job/backend/internal/model"
	"github.com/qingfang/go-job/backend/internal/service"
	"github.com/qingfang/go-job/backend/internal/trigger"
)

type Scheduler struct {
	cfg        config.Config
	repo       *service.Repository
	logger     *slog.Logger
	triggerSem chan struct{}
}

func New(cfg config.Config, repo *service.Repository, logger *slog.Logger) *Scheduler {
	return &Scheduler{
		cfg:        cfg,
		repo:       repo,
		logger:     logger,
		triggerSem: make(chan struct{}, cfg.Scheduler.TriggerConcurrency()),
	}
}

func (s *Scheduler) Start() {
	ticker := time.NewTicker(time.Second)
	go func() {
		for range ticker.C {
			s.tick(time.Now())
		}
	}()
}

func (s *Scheduler) tick(now time.Time) {
	if err := s.repo.PruneExpiredRegistries(now.Add(-s.cfg.Executor.RegistryTTL())); err != nil {
		s.logger.Warn("scheduler prune expired registries failed", "err", err)
	}
	jobs, err := s.repo.ListDueJobs(now.UnixMilli(), 20)
	if err != nil {
		s.logger.Warn("scheduler list due jobs failed", "err", err)
		return
	}
	for _, job := range jobs {
		if !s.acquireTriggerSlot(job.ID) {
			break
		}
		next := nextScheduleTime(job, now).UnixMilli()
		if err := s.repo.UpdateJobTriggerTime(job.ID, now.UnixMilli(), next); err != nil {
			s.logger.Warn("scheduler update trigger time failed", "jobId", job.ID, "err", err)
			s.releaseTriggerSlot()
			continue
		}
		go s.trigger(job.ID)
	}
}

func (s *Scheduler) trigger(jobID int64) {
	defer s.releaseTriggerSlot()
	_, err := trigger.NewRunner(s.cfg, s.repo).Trigger(jobID)
	if err != nil {
		s.logger.Warn("scheduler trigger failed", "jobId", jobID, "err", err)
	}
}

func (s *Scheduler) acquireTriggerSlot(jobID int64) bool {
	select {
	case s.triggerSem <- struct{}{}:
		return true
	default:
		s.logger.Warn("scheduler trigger concurrency limit reached", "jobId", jobID, "limit", cap(s.triggerSem))
		return false
	}
}

func (s *Scheduler) releaseTriggerSlot() {
	<-s.triggerSem
}

func scheduleInterval(job model.JobInfo) time.Duration {
	next := nextScheduleTime(job, time.Unix(0, 0))
	return next.Sub(time.Unix(0, 0))
}

func nextScheduleTime(job model.JobInfo, now time.Time) time.Time {
	conf := strings.TrimSpace(job.ScheduleConf)
	switch strings.ToUpper(strings.TrimSpace(job.ScheduleType)) {
	case "FIX_RATE", "FIX_DELAY":
		if seconds, err := strconv.Atoi(conf); err == nil && seconds > 0 {
			return now.Add(time.Duration(seconds) * time.Second)
		}
	case "CRON":
		cron, err := parseCronExpression(conf)
		if err == nil {
			if next, ok := cron.next(now); ok {
				return next
			}
		}
	}
	return now.Add(time.Minute)
}
