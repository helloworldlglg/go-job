package scheduler

import (
	"container/heap"
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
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
	queueMu    sync.Mutex
	queue      triggerQueue
	cancel     context.CancelFunc
	stopOnce   sync.Once
}

type queuedTrigger struct {
	jobID int64
	runAt time.Time
}

type triggerQueue []queuedTrigger

func (q triggerQueue) Len() int { return len(q) }
func (q triggerQueue) Less(i, j int) bool { return q[i].runAt.Before(q[j].runAt) }
func (q triggerQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *triggerQueue) Push(x any) { *q = append(*q, x.(queuedTrigger)) }
func (q *triggerQueue) Pop() any {
	old := *q
	n := len(old)
	item := old[n-1]
	*q = old[:n-1]
	return item
}

func New(cfg config.Config, repo *service.Repository, logger *slog.Logger) *Scheduler {
	s := &Scheduler{
		cfg:        cfg,
		repo:       repo,
		logger:     logger,
		triggerSem: make(chan struct{}, cfg.Scheduler.TriggerConcurrency()),
	}
	heap.Init(&s.queue)
	return s
}

func (s *Scheduler) Start() {
	s.StartWithContext(context.Background())
}

func (s *Scheduler) StartWithContext(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	ticker := time.NewTicker(time.Second)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.tick(time.Now())
			}
		}
	}()
}

func (s *Scheduler) Stop() {
	s.stopOnce.Do(func() {
		if s.cancel != nil {
			s.cancel()
		}
	})
}

func (s *Scheduler) tick(now time.Time) {
	releaseLock, err := s.repo.AcquireSchedulerLock("schedule_scan")
	if err != nil {
		if err != service.ErrSchedulerLockBusy {
			s.logger.Warn("scheduler acquire lock failed", "err", err)
		}
		s.dispatchDue(now)
		return
	}
	defer func() {
		if err := releaseLock(); err != nil {
			s.logger.Warn("scheduler release lock failed", "err", err)
		}
	}()
	if err := s.repo.PruneExpiredRegistries(now.Add(-s.cfg.Executor.RegistryTTL())); err != nil {
		s.logger.Warn("scheduler prune expired registries failed", "err", err)
	}
	jobs, err := s.repo.ListDueJobs(now.UnixMilli(), 20)
	if err != nil {
		s.logger.Warn("scheduler list due jobs failed", "err", err)
		return
	}
	for _, job := range jobs {
		shouldTrigger, lastTime, nextTime := scheduleMisfireWindow(job, now)
		if err := s.repo.UpdateJobTriggerTime(job.ID, lastTime, nextTime); err != nil {
			s.logger.Warn("scheduler update trigger time failed", "jobId", job.ID, "err", err)
			continue
		}
		if !shouldTrigger {
			continue
		}
		s.enqueue(job.ID, now)
	}
	s.dispatchDue(now)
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

func (s *Scheduler) enqueue(jobID int64, runAt time.Time) {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	heap.Push(&s.queue, queuedTrigger{jobID: jobID, runAt: runAt})
}

func (s *Scheduler) dispatchDue(now time.Time) {
	for {
		jobID, ok := s.popDue(now)
		if !ok {
			return
		}
		if !s.acquireTriggerSlot(jobID) {
			s.enqueue(jobID, now.Add(time.Second))
			return
		}
		go s.trigger(jobID)
	}
}

func (s *Scheduler) popDue(now time.Time) (int64, bool) {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	if len(s.queue) == 0 || s.queue[0].runAt.After(now) {
		return 0, false
	}
	item := heap.Pop(&s.queue).(queuedTrigger)
	return item.jobID, true
}

func scheduleInterval(job model.JobInfo) time.Duration {
	next := NextScheduleTime(job, time.Unix(0, 0))
	return next.Sub(time.Unix(0, 0))
}

func nextScheduleTime(job model.JobInfo, now time.Time) time.Time {
	return NextScheduleTime(job, now)
}

func NextScheduleTime(job model.JobInfo, now time.Time) time.Time {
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

func scheduleMisfireWindow(job model.JobInfo, now time.Time) (bool, int64, int64) {
	lastDue := job.TriggerNextTime
	if lastDue <= 0 {
		lastDue = now.UnixMilli()
	}
	nextBase := now
	shouldTrigger := true
	switch strings.ToUpper(strings.TrimSpace(job.MisfireStrategy)) {
	case "DO_NOTHING":
		if job.TriggerNextTime > 0 && job.TriggerNextTime < now.UnixMilli() {
			shouldTrigger = false
			nextBase = time.UnixMilli(job.TriggerNextTime)
		}
	case "FIRE_ONCE_NOW":
		nextBase = now
	default:
		nextBase = now
	}
	nextTime := NextScheduleTime(job, nextBase).UnixMilli()
	if nextTime <= now.UnixMilli() {
		nextTime = NextScheduleTime(job, now).UnixMilli()
	}
	return shouldTrigger, lastDue, nextTime
}

func NextTriggerTimes(scheduleType string, scheduleConf string, from time.Time, count int) ([]time.Time, error) {
	if count <= 0 {
		return nil, nil
	}
	switch strings.ToUpper(strings.TrimSpace(scheduleType)) {
	case "", "NONE":
		return nil, nil
	case "FIX_RATE", "FIX_DELAY":
		seconds, err := strconv.Atoi(strings.TrimSpace(scheduleConf))
		if err != nil || seconds <= 0 {
			return nil, fmt.Errorf("invalid fixed interval: %s", scheduleConf)
		}
		result := make([]time.Time, 0, count)
		next := from
		for i := 0; i < count; i++ {
			next = next.Add(time.Duration(seconds) * time.Second)
			result = append(result, next)
		}
		return result, nil
	case "CRON":
		cron, err := parseCronExpression(strings.TrimSpace(scheduleConf))
		if err != nil {
			return nil, err
		}
		result := make([]time.Time, 0, count)
		next := from
		for i := 0; i < count; i++ {
			calculated, ok := cron.next(next)
			if !ok {
				break
			}
			result = append(result, calculated)
			next = calculated
		}
		return result, nil
	default:
		return nil, fmt.Errorf("unsupported schedule type: %s", scheduleType)
	}
}
