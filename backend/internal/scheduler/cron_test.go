package scheduler

import (
	"testing"
	"time"

	"github.com/qingfang/go-job/backend/internal/model"
)

func TestNextScheduleTimeCronEveryFiveSeconds(t *testing.T) {
	now := time.Date(2026, 6, 6, 10, 0, 1, 200*int(time.Millisecond), time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0/5 * * * * ?"}, now)
	want := time.Date(2026, 6, 6, 10, 0, 5, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronMinuteStep(t *testing.T) {
	now := time.Date(2026, 6, 6, 10, 2, 30, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 0/5 * * * ?"}, now)
	want := time.Date(2026, 6, 6, 10, 5, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronDailyAtFixedTime(t *testing.T) {
	now := time.Date(2026, 6, 6, 10, 2, 30, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 30 9 * * ?"}, now)
	want := time.Date(2026, 6, 7, 9, 30, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronListAndRange(t *testing.T) {
	now := time.Date(2026, 6, 6, 10, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "10,20 1-2 10 * * ?"}, now)
	want := time.Date(2026, 6, 6, 10, 1, 10, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronQuartzWeekday(t *testing.T) {
	now := time.Date(2026, 6, 6, 10, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 0 9 ? * 2"}, now)
	want := time.Date(2026, 6, 8, 9, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronMonthAndWeekdayAliases(t *testing.T) {
	now := time.Date(2025, 12, 31, 10, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 0 9 ? JAN MON"}, now)
	want := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronLastDayOfMonth(t *testing.T) {
	now := time.Date(2026, 2, 27, 9, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 0 8 L * ?"}, now)
	want := time.Date(2026, 2, 28, 8, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronLastWeekdayOfMonth(t *testing.T) {
	now := time.Date(2026, 10, 29, 9, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 0 8 LW * ?"}, now)
	want := time.Date(2026, 10, 30, 8, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronNearestWeekday(t *testing.T) {
	now := time.Date(2026, 5, 14, 9, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 0 8 15W * ?"}, now)
	want := time.Date(2026, 5, 15, 8, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronNearestWeekdayDoesNotCrossMonthStart(t *testing.T) {
	now := time.Date(2026, 7, 31, 9, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 0 8 1W * ?"}, now)
	want := time.Date(2026, 8, 3, 8, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronNthWeekday(t *testing.T) {
	now := time.Date(2026, 6, 6, 10, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 0 9 ? * MON#2"}, now)
	want := time.Date(2026, 6, 8, 9, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronLastWeekdayInWeekField(t *testing.T) {
	now := time.Date(2026, 6, 6, 10, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 0 9 ? * FRIL"}, now)
	want := time.Date(2026, 6, 26, 9, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronLastWeekdayInWeekFieldNumeric(t *testing.T) {
	now := time.Date(2026, 6, 6, 10, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 0 9 ? * 6L"}, now)
	want := time.Date(2026, 6, 26, 9, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronCalendarDayFallsBackToBaseDay(t *testing.T) {
	now := time.Date(2026, 6, 14, 10, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 0 8 15C * ?"}, now)
	want := time.Date(2026, 6, 15, 8, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronCalendarDayDefaultsToFirstDay(t *testing.T) {
	now := time.Date(2026, 6, 2, 10, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 0 8 C * ?"}, now)
	want := time.Date(2026, 7, 1, 8, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronCalendarWeekdayFallsBackToBaseWeekday(t *testing.T) {
	now := time.Date(2026, 6, 6, 10, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "0 0 9 ? * MONC"}, now)
	want := time.Date(2026, 6, 8, 9, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("unexpected next time: want %s got %s", want, next)
	}
}

func TestNextScheduleTimeCronFallsBackOnInvalidExpression(t *testing.T) {
	now := time.Date(2026, 6, 6, 10, 0, 0, 0, time.UTC)
	next := nextScheduleTime(model.JobInfo{ScheduleType: "CRON", ScheduleConf: "bad cron"}, now)
	want := now.Add(time.Minute)
	if !next.Equal(want) {
		t.Fatalf("unexpected fallback time: want %s got %s", want, next)
	}
}

func TestScheduleMisfireWindowDoNothingSkipsCatchUpRun(t *testing.T) {
	now := time.Date(2026, 6, 7, 10, 0, 0, 0, time.UTC)
	job := model.JobInfo{
		ScheduleType:    "FIX_RATE",
		ScheduleConf:    "60",
		MisfireStrategy: "DO_NOTHING",
		TriggerNextTime: now.Add(-2 * time.Minute).UnixMilli(),
	}
	shouldTrigger, lastTime, nextTime := scheduleMisfireWindow(job, now)
	if shouldTrigger {
		t.Fatal("DO_NOTHING should skip misfire catch-up run")
	}
	if lastTime != job.TriggerNextTime {
		t.Fatalf("unexpected lastTime: want %d got %d", job.TriggerNextTime, lastTime)
	}
	wantNext := now.Add(1 * time.Minute).UnixMilli()
	if nextTime != wantNext {
		t.Fatalf("unexpected nextTime: want %d got %d", wantNext, nextTime)
	}
}

func TestScheduleMisfireWindowFireOnceNowTriggersCatchUpRun(t *testing.T) {
	now := time.Date(2026, 6, 7, 10, 0, 0, 0, time.UTC)
	job := model.JobInfo{
		ScheduleType:    "FIX_RATE",
		ScheduleConf:    "60",
		MisfireStrategy: "FIRE_ONCE_NOW",
		TriggerNextTime: now.Add(-2 * time.Minute).UnixMilli(),
	}
	shouldTrigger, lastTime, nextTime := scheduleMisfireWindow(job, now)
	if !shouldTrigger {
		t.Fatal("FIRE_ONCE_NOW should execute one catch-up run")
	}
	if lastTime != job.TriggerNextTime {
		t.Fatalf("unexpected lastTime: want %d got %d", job.TriggerNextTime, lastTime)
	}
	wantNext := now.Add(1 * time.Minute).UnixMilli()
	if nextTime != wantNext {
		t.Fatalf("unexpected nextTime: want %d got %d", wantNext, nextTime)
	}
}
