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
	"github.com/qingfang/go-job/backend/pkg/protocol"
)

const schedulePreReadWindow = 5 * time.Second
const scheduleStopDrainWindow = 10 * time.Second
const scheduleTriggerStatusUnchanged = -1

type Scheduler struct {
	cfg               config.Config
	repo              *service.Repository
	logger            *slog.Logger
	dispatcher        *trigger.Dispatcher
	queueMu           sync.Mutex
	queue             triggerQueue
	stopping          bool
	cancel            context.CancelFunc
	stopOnce          sync.Once
	lastRegistryPrune time.Time
	lastReportSync    time.Time
	lastLogClean      time.Time
	lastFailMonitor   time.Time
	lastLostMonitor   time.Time
}

type queuedTrigger struct {
	jobID       int64
	runAt       time.Time
	triggerType trigger.TriggerType
}

type triggerQueue []queuedTrigger

func (q triggerQueue) Len() int           { return len(q) }
func (q triggerQueue) Less(i, j int) bool { return q[i].runAt.Before(q[j].runAt) }
func (q triggerQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *triggerQueue) Push(x any)        { *q = append(*q, x.(queuedTrigger)) }
func (q *triggerQueue) Pop() any {
	old := *q
	n := len(old)
	item := old[n-1]
	*q = old[:n-1]
	return item
}

func New(cfg config.Config, repo *service.Repository, logger *slog.Logger, dispatchers ...*trigger.Dispatcher) *Scheduler {
	dispatcher := trigger.NewDispatcher(cfg, repo)
	if len(dispatchers) > 0 && dispatchers[0] != nil {
		dispatcher = dispatchers[0]
	}
	s := &Scheduler{
		cfg:        cfg,
		repo:       repo,
		logger:     logger,
		dispatcher: dispatcher,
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
	s.setStopping(false)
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
		s.setStopping(true)
		if s.cancel != nil {
			s.cancel()
		}
		s.drainPendingTriggers(scheduleStopDrainWindow)
	})
}

func (s *Scheduler) tick(now time.Time) {
	if !s.cfg.Scheduler.Enabled && !s.maintenanceDue(now) {
		return
	}
	releaseLock, err := s.repo.AcquireSchedulerLock("schedule_lock")
	if err != nil {
		if err != service.ErrSchedulerLockBusy {
			s.logger.Warn("scheduler acquire lock failed", "err", err)
		}
		if s.cfg.Scheduler.Enabled {
			s.dispatchDue(now)
		}
		return
	}
	defer func() {
		if err := releaseLock(); err != nil {
			s.logger.Warn("scheduler release lock failed", "err", err)
		}
	}()
	s.runBackgroundMonitors(now)
	if s.shouldPruneRegistries(now) {
		s.lastRegistryPrune = now
		registryCutoff := now.Add(-s.cfg.Executor.RegistryTTL())
		if err := s.repo.PruneExpiredRegistries(registryCutoff); err != nil {
			s.logger.Warn("scheduler prune expired registries failed", "err", err)
		}
		if _, err := s.repo.RefreshAutoRegistryAddressLists(registryCutoff); err != nil {
			s.logger.Warn("scheduler refresh auto registry address lists failed", "err", err)
		}
	}
	if !s.cfg.Scheduler.Enabled {
		return
	}
	preReadCount := (s.cfg.Scheduler.FastTriggerConcurrency() + s.cfg.Scheduler.SlowTriggerConcurrency()) * 10
	if preReadCount < 20 {
		preReadCount = 20
	}
	jobs, err := s.repo.ListDueJobs(now.Add(schedulePreReadWindow).UnixMilli(), preReadCount)
	if err != nil {
		s.logger.Warn("scheduler list due jobs failed", "err", err)
		return
	}
	for _, job := range jobs {
		shouldTrigger, runAt, triggerType, triggerStatus, lastTime, nextTime := scheduleMisfireWindowDetailed(job, now)
		updated, err := s.repo.UpdateScheduledJob(job.ID, triggerStatus, lastTime, nextTime)
		if err != nil {
			s.logger.Warn("scheduler update trigger time failed", "jobId", job.ID, "err", err)
			continue
		}
		if !updated {
			continue
		}
		if !shouldTrigger {
			continue
		}
		s.enqueue(job.ID, runAt, triggerType)
	}
	s.dispatchDue(now)
}

func (s *Scheduler) maintenanceDue(now time.Time) bool {
	logCleanDue := false
	if s.cfg.Scheduler.EffectiveLogRetentionDays() > 0 {
		logCleanDue = s.lastLogClean.IsZero() || now.Sub(s.lastLogClean) >= 24*time.Hour
	}
	return s.shouldPruneRegistries(now) ||
		s.lastReportSync.IsZero() || now.Sub(s.lastReportSync) >= time.Minute ||
		logCleanDue ||
		s.lastLostMonitor.IsZero() || now.Sub(s.lastLostMonitor) >= time.Minute ||
		s.lastFailMonitor.IsZero() || now.Sub(s.lastFailMonitor) >= 10*time.Second
}

func (s *Scheduler) shouldPruneRegistries(now time.Time) bool {
	return s.lastRegistryPrune.IsZero() || now.Sub(s.lastRegistryPrune) >= 30*time.Second
}

func (s *Scheduler) runBackgroundMonitors(now time.Time) {
	if s.lastReportSync.IsZero() || now.Sub(s.lastReportSync) >= time.Minute {
		s.lastReportSync = now
		if err := s.repo.RefreshRecentLogReports(now, 3); err != nil {
			s.logger.Warn("scheduler refresh recent log reports failed", "err", err)
		}
	}
	if retentionDays := s.cfg.Scheduler.EffectiveLogRetentionDays(); retentionDays > 0 && (s.lastLogClean.IsZero() || now.Sub(s.lastLogClean) >= 24*time.Hour) {
		cutoff := startOfDay(now.AddDate(0, 0, -retentionDays))
		affected, err := s.repo.ClearLogsBefore(cutoff, 1000)
		if err != nil {
			s.logger.Warn("scheduler clean expired logs failed", "retentionDays", retentionDays, "err", err)
		} else if affected > 0 {
			s.lastLogClean = now
			s.logger.Info("scheduler cleaned expired logs", "retentionDays", retentionDays, "affected", affected)
		} else {
			s.lastLogClean = now
		}
	}
	if s.lastLostMonitor.IsZero() || now.Sub(s.lastLostMonitor) >= time.Minute {
		s.lastLostMonitor = now
		s.markLostRunningLogs(now)
	}
	if s.lastFailMonitor.IsZero() || now.Sub(s.lastFailMonitor) >= 10*time.Second {
		s.lastFailMonitor = now
		s.processFailedLogs()
	}
}

func (s *Scheduler) markLostRunningLogs(now time.Time) {
	logIDs, err := s.repo.FindLostJobLogIDs(now.Add(-10*time.Minute), 1000)
	if err != nil {
		s.logger.Warn("scheduler find lost running logs failed", "err", err)
		return
	}
	for _, logID := range logIDs {
		if err := s.repo.UpdateLogHandle(logID, protocol.ReturnFailCode, "任务结果丢失，标记失败"); err != nil {
			s.logger.Warn("scheduler mark lost running log failed", "logId", logID, "err", err)
		}
	}
}

func (s *Scheduler) processFailedLogs() {
	logIDs, err := s.repo.FindFailLogIDs(1000)
	if err != nil {
		s.logger.Warn("scheduler find failed logs failed", "err", err)
		return
	}
	runner := trigger.NewRunnerWithDispatcher(s.cfg, s.repo, s.dispatcher)
	for _, logID := range logIDs {
		locked, err := s.repo.UpdateLogAlarmStatus(logID, 0, -1)
		if err != nil {
			s.logger.Warn("scheduler lock failed log failed", "logId", logID, "err", err)
			continue
		}
		if !locked {
			continue
		}
		logRow, err := s.repo.GetLog(logID)
		if err != nil {
			s.logger.Warn("scheduler load failed log failed", "logId", logID, "err", err)
			_, _ = s.repo.UpdateLogAlarmStatus(logID, -1, trigger.AlarmStatusFailed)
			continue
		}
		alarmStatus := runner.ProcessFailedLog(*logRow)
		if alarmStatus == 0 || alarmStatus == -1 {
			alarmStatus = trigger.AlarmStatusFailed
		}
		if _, err := s.repo.UpdateLogAlarmStatus(logID, -1, alarmStatus); err != nil {
			s.logger.Warn("scheduler update failed log alarm status failed", "logId", logID, "err", err)
		}
	}
}

func (s *Scheduler) trigger(jobID int64, triggerType trigger.TriggerType) {
	if triggerType == "" {
		triggerType = trigger.TriggerTypeCron
	}
	_, err := trigger.NewRunner(s.cfg, s.repo).TriggerWithType(jobID, triggerType)
	if err != nil {
		s.logger.Warn("scheduler trigger failed", "jobId", jobID, "triggerType", triggerType, "err", err)
	}
}

func (s *Scheduler) enqueue(jobID int64, runAt time.Time, triggerType trigger.TriggerType) {
	if triggerType == "" {
		triggerType = trigger.TriggerTypeCron
	}
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	if s.stopping {
		return
	}
	heap.Push(&s.queue, queuedTrigger{jobID: jobID, runAt: runAt, triggerType: triggerType})
}

func (s *Scheduler) setStopping(stopping bool) {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	s.stopping = stopping
}

func (s *Scheduler) dispatchDue(now time.Time) {
	for {
		item, ok := s.popDue(now)
		if !ok {
			return
		}
		item := item
		s.dispatcher.Dispatch(item.jobID, func() {
			s.trigger(item.jobID, item.triggerType)
		})
	}
}

func (s *Scheduler) popDue(now time.Time) (queuedTrigger, bool) {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	if len(s.queue) == 0 || s.queue[0].runAt.After(now) {
		return queuedTrigger{}, false
	}
	item := heap.Pop(&s.queue).(queuedTrigger)
	return item, true
}

func (s *Scheduler) drainPendingTriggers(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for {
		now := time.Now()
		s.dispatchDue(now)
		nextRunAt, ok := s.nextQueuedRunAt()
		if !ok {
			return
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			pending := s.pendingQueueLen()
			if pending > 0 {
				s.logger.Warn("scheduler stop drain timeout", "pending", pending, "timeout", timeout)
			}
			return
		}
		wait := time.Until(nextRunAt)
		if wait <= 0 {
			continue
		}
		if wait > remaining {
			wait = remaining
		}
		time.Sleep(wait)
	}
}

func (s *Scheduler) nextQueuedRunAt() (time.Time, bool) {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	if len(s.queue) == 0 {
		return time.Time{}, false
	}
	return s.queue[0].runAt, true
}

func (s *Scheduler) pendingQueueLen() int {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	return len(s.queue)
}

func scheduleInterval(job model.JobInfo) time.Duration {
	next := NextScheduleTime(job, time.Unix(0, 0))
	return next.Sub(time.Unix(0, 0))
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func nextScheduleTime(job model.JobInfo, now time.Time) time.Time {
	return NextScheduleTime(job, now)
}

func NextScheduleTime(job model.JobInfo, now time.Time) time.Time {
	next, ok := GenerateNextScheduleTime(job, now)
	if ok {
		return next
	}
	return now.Add(time.Minute)
}

func GenerateNextScheduleTime(job model.JobInfo, now time.Time) (time.Time, bool) {
	conf := strings.TrimSpace(job.ScheduleConf)
	switch strings.ToUpper(strings.TrimSpace(job.ScheduleType)) {
	case "FIX_RATE":
		if seconds, err := strconv.Atoi(conf); err == nil && seconds > 0 {
			return nextFixRateScheduleTime(now, seconds), true
		}
	case "CRON":
		cron, err := parseCronExpression(conf)
		if err == nil {
			if next, ok := cron.next(now); ok {
				return next, true
			}
		}
	}
	return time.Time{}, false
}

func nextFixRateScheduleTime(from time.Time, seconds int) time.Time {
	next := from.Add(time.Duration(seconds) * time.Second)
	if next.Nanosecond() != 0 {
		next = next.Truncate(time.Second).Add(time.Second)
	}
	return next
}

func scheduleMisfireWindow(job model.JobInfo, now time.Time) (bool, int64, int64) {
	shouldTrigger, _, _, _, lastTime, nextTime := scheduleMisfireWindowDetailed(job, now)
	return shouldTrigger, lastTime, nextTime
}

func scheduleMisfireWindowDetailed(job model.JobInfo, now time.Time) (bool, time.Time, trigger.TriggerType, int, int64, int64) {
	lastDue := job.TriggerNextTime
	if lastDue <= 0 {
		lastDue = now.UnixMilli()
	}
	dueAt := time.UnixMilli(lastDue)
	if job.TriggerNextTime <= 0 {
		dueAt = now
	}
	runAt := dueAt
	triggerType := trigger.TriggerTypeCron
	shouldTrigger := true

	var nextBase time.Time
	if now.After(dueAt.Add(schedulePreReadWindow)) {
		nextBase = now
		switch strings.ToUpper(strings.TrimSpace(job.MisfireStrategy)) {
		case "FIRE_ONCE_NOW":
			runAt = now
			triggerType = trigger.TriggerTypeMisfire
		default:
			shouldTrigger = false
		}
	} else if !now.Before(dueAt) {
		nextBase = now
		runAt = now
	} else {
		nextBase = dueAt
	}

	next, ok := GenerateNextScheduleTime(job, nextBase)
	if !ok {
		return shouldTrigger, runAt, triggerType, 0, 0, 0
	}
	return shouldTrigger, runAt, triggerType, scheduleTriggerStatusUnchanged, lastDue, next.UnixMilli()
}

func NextTriggerTimes(scheduleType string, scheduleConf string, from time.Time, count int) ([]time.Time, error) {
	if count <= 0 {
		return nil, nil
	}
	switch strings.ToUpper(strings.TrimSpace(scheduleType)) {
	case "", "NONE":
		return nil, nil
	case "FIX_RATE":
		seconds, err := strconv.Atoi(strings.TrimSpace(scheduleConf))
		if err != nil || seconds <= 0 {
			return nil, fmt.Errorf("invalid fixed interval: %s", scheduleConf)
		}
		result := make([]time.Time, 0, count)
		next := from
		for i := 0; i < count; i++ {
			next = nextFixRateScheduleTime(next, seconds)
			result = append(result, next)
		}
		return result, nil
	case "FIX_DELAY":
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
