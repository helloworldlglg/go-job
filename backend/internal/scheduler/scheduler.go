package scheduler

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/qingfang/go-job/backend/internal/config"
	"github.com/qingfang/go-job/backend/internal/model"
	"github.com/qingfang/go-job/backend/internal/service"
	executorclient "github.com/qingfang/go-job/backend/pkg/client"
	"github.com/qingfang/go-job/backend/pkg/protocol"
)

type Scheduler struct {
	cfg    config.Config
	repo   *service.Repository
	logger *slog.Logger
}

func New(cfg config.Config, repo *service.Repository, logger *slog.Logger) *Scheduler {
	return &Scheduler{cfg: cfg, repo: repo, logger: logger}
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
	if err := s.repo.PruneExpiredRegistries(now.Add(-90 * time.Second)); err != nil {
		s.logger.Warn("scheduler prune expired registries failed", "err", err)
	}
	jobs, err := s.repo.ListDueJobs(now.UnixMilli(), 20)
	if err != nil {
		s.logger.Warn("scheduler list due jobs failed", "err", err)
		return
	}
	for _, job := range jobs {
		next := now.Add(scheduleInterval(job)).UnixMilli()
		if err := s.repo.UpdateJobTriggerTime(job.ID, now.UnixMilli(), next); err != nil {
			s.logger.Warn("scheduler update trigger time failed", "jobId", job.ID, "err", err)
			continue
		}
		s.trigger(job.ID)
	}
}

func (s *Scheduler) trigger(jobID int64) {
	job, logRow, err := s.repo.CreateTriggerLog(jobID)
	if err != nil {
		s.logger.Warn("scheduler create trigger log failed", "jobId", jobID, "err", err)
		return
	}
	if logRow.ExecutorAddress == "" {
		_ = s.repo.UpdateLogHandle(logRow.ID, 500, "未找到可用执行器地址")
		return
	}
	timeout := 5 * time.Second
	if job.ExecutorTimeout > 0 {
		timeout = time.Duration(job.ExecutorTimeout) * time.Second
	}
	ret, err := executorclient.ExecutorClient{
		BaseURL: logRow.ExecutorAddress,
		Token:   s.cfg.Executor.Token,
		Client:  &http.Client{Timeout: timeout},
	}.Run(protocol.TriggerParam{
		JobID:                 job.ID,
		ExecutorHandler:       job.ExecutorHandler,
		ExecutorParams:        job.ExecutorParam,
		ExecutorBlockStrategy: job.ExecutorBlockStrategy,
		ExecutorTimeout:       job.ExecutorTimeout,
		LogID:                 logRow.ID,
		LogDateTime:           time.Now().UnixMilli(),
		GlueType:              job.GlueType,
		BroadcastIndex:        0,
		BroadcastTotal:        1,
	})
	if err != nil {
		_ = s.repo.UpdateLogHandle(logRow.ID, 500, err.Error())
		return
	}
	msg := ret.Msg
	if msg == "" {
		msg = "success"
	}
	_ = s.repo.UpdateLogHandle(logRow.ID, ret.Code, msg)
}

func scheduleInterval(job model.JobInfo) time.Duration {
	conf := strings.TrimSpace(job.ScheduleConf)
	switch strings.ToUpper(strings.TrimSpace(job.ScheduleType)) {
	case "FIX_RATE", "FIX_DELAY":
		if seconds, err := strconv.Atoi(conf); err == nil && seconds > 0 {
			return time.Duration(seconds) * time.Second
		}
	case "CRON":
		if strings.HasPrefix(conf, "0/") {
			part := strings.Fields(conf)[0]
			secondsText := strings.TrimPrefix(part, "0/")
			if seconds, err := strconv.Atoi(secondsText); err == nil && seconds > 0 {
				return time.Duration(seconds) * time.Second
			}
		}
	}
	return time.Minute
}
