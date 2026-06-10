package trigger

import (
	"log/slog"
	"sync"
	"time"

	"github.com/qingfang/go-job/backend/internal/config"
	"github.com/qingfang/go-job/backend/internal/service"
)

const (
	fastTriggerQueueCapacity = 2000
	slowTriggerQueueCapacity = 5000
	triggerSlowThreshold     = 10
	triggerTimeoutThreshold  = 500 * time.Millisecond
)

type Dispatcher struct {
	cfg           config.Config
	repo          *service.Repository
	fast          *triggerLane
	slow          *triggerLane
	timeoutMu     sync.Mutex
	timeoutMinute int64
	timeoutCounts map[int64]int
}

type triggerTask struct {
	jobID int64
	fn    func()
}

type triggerLane struct {
	name  string
	queue chan triggerTask
	mu    sync.Mutex
	done  bool
}

func NewDispatcher(cfg config.Config, repo *service.Repository) *Dispatcher {
	return &Dispatcher{
		cfg:           cfg,
		repo:          repo,
		fast:          newTriggerLane("fast", cfg.Scheduler.FastTriggerConcurrency(), fastTriggerQueueCapacity),
		slow:          newTriggerLane("slow", cfg.Scheduler.SlowTriggerConcurrency(), slowTriggerQueueCapacity),
		timeoutCounts: map[int64]int{},
	}
}

func newTriggerLane(name string, workers int, capacity int) *triggerLane {
	if workers < 1 {
		workers = 1
	}
	lane := &triggerLane{name: name, queue: make(chan triggerTask, capacity)}
	for i := 0; i < workers; i++ {
		go lane.worker()
	}
	return lane
}

func (l *triggerLane) submit(task triggerTask) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done {
		return false
	}
	select {
	case l.queue <- task:
		return true
	default:
		slog.Error("xxl-job admin trigger pool execute too fast", "lane", l.name, "jobId", task.jobID)
		return false
	}
}

func (l *triggerLane) stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done {
		return
	}
	l.done = true
	close(l.queue)
}

func (l *triggerLane) worker() {
	for task := range l.queue {
		if task.fn != nil {
			task.fn()
		}
	}
}

func (d *Dispatcher) Dispatch(jobID int64, fn func()) bool {
	if d == nil {
		go fn()
		return true
	}
	lane := d.chooseLane(jobID, time.Now())
	target := d.fast
	if lane == "slow" {
		target = d.slow
	}
	return target.submit(triggerTask{
		jobID: jobID,
		fn: func() {
			d.run(jobID, fn)
		},
	})
}

func (d *Dispatcher) run(jobID int64, fn func()) {
	start := time.Now()
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("xxl-job admin trigger execution failed", "jobId", jobID, "err", recovered)
		}
		if time.Since(start) > triggerTimeoutThreshold {
			d.recordTimeout(jobID, time.Now())
		}
	}()
	fn()
}

func (d *Dispatcher) chooseLane(jobID int64, now time.Time) string {
	d.timeoutMu.Lock()
	defer d.timeoutMu.Unlock()
	d.resetTimeoutCountsLocked(now)
	if d.timeoutCounts[jobID] > triggerSlowThreshold {
		return "slow"
	}
	return "fast"
}

func (d *Dispatcher) recordTimeout(jobID int64, now time.Time) {
	d.timeoutMu.Lock()
	defer d.timeoutMu.Unlock()
	d.resetTimeoutCountsLocked(now)
	d.timeoutCounts[jobID]++
}

func (d *Dispatcher) resetTimeoutCountsLocked(now time.Time) {
	minute := now.Unix() / 60
	if d.timeoutMinute == minute {
		return
	}
	d.timeoutMinute = minute
	d.timeoutCounts = map[int64]int{}
}

func (d *Dispatcher) Stop() {
	if d == nil {
		return
	}
	if d.fast != nil {
		d.fast.stop()
	}
	if d.slow != nil {
		d.slow.stop()
	}
}

func (d *Dispatcher) Runner() Runner {
	if d == nil {
		return Runner{}
	}
	return NewRunnerWithDispatcher(d.cfg, d.repo, d)
}
