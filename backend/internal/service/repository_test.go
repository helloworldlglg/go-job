package service

import (
	"testing"
	"time"

	"github.com/qingfang/go-job/backend/internal/config"
	"github.com/qingfang/go-job/backend/internal/db"
	"github.com/qingfang/go-job/backend/internal/model"
)

func TestRepositoryGroupCRUD(t *testing.T) {
	database, err := db.Connect(config.DatabaseConfig{Driver: "sqlite3", DSN: "file:repo-test?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RunMigrations(database, "../../migrations", "up"); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database)
	if err := repo.UpsertGroup(model.JobGroup{AppName: "demo", Title: "示例执行器"}); err != nil {
		t.Fatal(err)
	}
	groups, err := repo.ListGroups()
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].AppName != "demo" {
		t.Fatalf("unexpected groups: %+v", groups)
	}
}

func TestRepositoryRegistryListAndPrune(t *testing.T) {
	database, err := db.Connect(config.DatabaseConfig{Driver: "sqlite3", DSN: "file:repo-registry-test?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RunMigrations(database, "../../migrations", "up"); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database)
	if err := repo.UpsertGroup(model.JobGroup{AppName: "demo", Title: "示例执行器"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.RegisterExecutor("demo", "http://127.0.0.1:9999"); err != nil {
		t.Fatal(err)
	}
	groups, err := repo.ListGroups()
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].RegistryList != "http://127.0.0.1:9999" {
		t.Fatalf("unexpected registry list: %+v", groups)
	}
	if _, err := repo.db.Exec(`UPDATE xxl_job_registry SET update_time=?`, time.Now().Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := repo.PruneExpiredRegistries(time.Now().Add(-90 * time.Second)); err != nil {
		t.Fatal(err)
	}
	groups, err = repo.ListGroups()
	if err != nil {
		t.Fatal(err)
	}
	if groups[0].RegistryList != "" {
		t.Fatalf("expired registry should be pruned: %+v", groups)
	}
}

func TestRepositoryRegistryTTLIsConfigurable(t *testing.T) {
	database, err := db.Connect(config.DatabaseConfig{Driver: "sqlite3", DSN: "file:repo-registry-ttl-test?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RunMigrations(database, "../../migrations", "up"); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database)
	if err := repo.UpsertGroup(model.JobGroup{AppName: "demo", Title: "示例执行器"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.RegisterExecutor("demo", "http://127.0.0.1:9999"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.db.Exec(`UPDATE xxl_job_registry SET update_time=?`, time.Now().Add(-45*time.Second)); err != nil {
		t.Fatal(err)
	}
	groups, err := repo.ListGroups()
	if err != nil {
		t.Fatal(err)
	}
	if groups[0].RegistryList == "" {
		t.Fatalf("registry should be active with default ttl: %+v", groups[0])
	}
	repo.SetRegistryTTL(30 * time.Second)
	groups, err = repo.ListGroups()
	if err != nil {
		t.Fatal(err)
	}
	if groups[0].RegistryList != "" {
		t.Fatalf("registry should expire with configured ttl: %+v", groups[0])
	}
}

func TestRepositoryUsersAndReports(t *testing.T) {
	database, err := db.Connect(config.DatabaseConfig{Driver: "sqlite3", DSN: "file:repo-users-test?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RunMigrations(database, "../../migrations", "up"); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database)
	if err := repo.SeedAdmin("admin", "admin123"); err != nil {
		t.Fatal(err)
	}
	users, err := repo.ListUsers()
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].Password == "admin123" {
		t.Fatalf("unexpected users: %+v", users)
	}
	if err := repo.SaveUser(model.User{Username: "operator", Role: 0, Permission: "1"}, "operator123"); err != nil {
		t.Fatal(err)
	}
	users, err = repo.ListUsers()
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 {
		t.Fatalf("want 2 users got %+v", users)
	}
	if err := repo.DeleteUser(users[0].ID, "admin"); err != nil {
		t.Fatal(err)
	}
	users, err = repo.ListUsers()
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].Username != "admin" {
		t.Fatalf("unexpected users after delete: %+v", users)
	}
	if err := repo.DeleteUser(users[0].ID, "admin"); err != ErrDeleteCurrentUser {
		t.Fatalf("want ErrDeleteCurrentUser got %v", err)
	}
	if err := repo.ChangePassword("admin", "new-password"); err != nil {
		t.Fatal(err)
	}
	reports, err := repo.ListReports()
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 0 {
		t.Fatalf("unexpected reports: %+v", reports)
	}
}

func TestRepositoryMaintainsLogReports(t *testing.T) {
	database, err := db.Connect(config.DatabaseConfig{Driver: "sqlite3", DSN: "file:repo-log-report-test?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RunMigrations(database, "../../migrations", "up"); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database)
	job := model.JobInfo{ID: 11, JobGroup: 1, ExecutorHandler: "demoHandler"}

	first, err := repo.CreateTriggerLogWithAddress(job, "http://executor", "first trigger")
	if err != nil {
		t.Fatal(err)
	}
	second, err := repo.CreateTriggerLogWithAddress(job, "http://executor", "second trigger")
	if err != nil {
		t.Fatal(err)
	}
	assertReportCounts(t, repo, 2, 0, 0)

	if err := repo.UpdateLogHandle(first.ID, 200, "success"); err != nil {
		t.Fatal(err)
	}
	assertReportCounts(t, repo, 1, 1, 0)

	if err := repo.UpdateLogHandle(second.ID, 500, "failed"); err != nil {
		t.Fatal(err)
	}
	assertReportCounts(t, repo, 0, 1, 1)

	if err := repo.UpdateLogHandle(second.ID, 200, "callback corrected"); err != nil {
		t.Fatal(err)
	}
	assertReportCounts(t, repo, 0, 2, 0)
}

func TestRepositoryClearLogsAdjustsReportCounts(t *testing.T) {
	database, err := db.Connect(config.DatabaseConfig{Driver: "sqlite3", DSN: "file:repo-clear-log-report-test?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RunMigrations(database, "../../migrations", "up"); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database)
	job := model.JobInfo{ID: 21, JobGroup: 2, ExecutorHandler: "clearLogHandler"}

	runningLog, err := repo.CreateTriggerLogWithAddress(job, "http://executor", "running trigger")
	if err != nil {
		t.Fatal(err)
	}
	successLog, err := repo.CreateTriggerLogWithAddress(job, "http://executor", "success trigger")
	if err != nil {
		t.Fatal(err)
	}
	failLog, err := repo.CreateTriggerLogWithAddress(job, "http://executor", "fail trigger")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateLogHandle(successLog.ID, 200, "success"); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateLogHandle(failLog.ID, 500, "failed"); err != nil {
		t.Fatal(err)
	}
	assertReportCounts(t, repo, 1, 1, 1)

	affected, err := repo.ClearLogs(job.JobGroup, job.ID, 9)
	if err != nil {
		t.Fatal(err)
	}
	if affected != 3 {
		t.Fatalf("unexpected clear log affected rows: got %d want 3", affected)
	}
	assertReportCounts(t, repo, 0, 0, 0)

	logs, err := repo.ListLogs()
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 0 {
		t.Fatalf("expected logs to be cleared, got %+v", logs)
	}

	if _, err := repo.GetLog(runningLog.ID); err == nil {
		t.Fatal("expected cleared running log to be missing")
	}
}

func TestRepositoryReportOverviewAggregatesMultipleDays(t *testing.T) {
	database, err := db.Connect(config.DatabaseConfig{Driver: "sqlite3", DSN: "file:repo-report-overview-test?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RunMigrations(database, "../../migrations", "up"); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database)

	day1 := time.Date(2026, 6, 7, 0, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 6, 6, 0, 0, 0, 0, time.UTC)
	if _, err := repo.db.Exec(`INSERT INTO xxl_job_log_report(trigger_day, running_count, suc_count, fail_count) VALUES (?, ?, ?, ?)`, day1, 1, 2, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.db.Exec(`INSERT INTO xxl_job_log_report(trigger_day, running_count, suc_count, fail_count) VALUES (?, ?, ?, ?)`, day2, 4, 5, 6); err != nil {
		t.Fatal(err)
	}

	overview, err := repo.ReportOverview()
	if err != nil {
		t.Fatal(err)
	}
	if len(overview.Items) != 2 {
		t.Fatalf("unexpected overview items: %+v", overview.Items)
	}
	if overview.Summary.ReportDayCount != 2 || overview.Summary.RunningCount != 5 || overview.Summary.SucCount != 7 || overview.Summary.FailCount != 9 || overview.Summary.TotalCount != 21 {
		t.Fatalf("unexpected overview summary: %+v", overview.Summary)
	}
	if overview.Latest == nil || !overview.Latest.TriggerDay.Equal(day1) {
		t.Fatalf("unexpected latest report: %+v", overview.Latest)
	}
	if overview.Range.LatestTriggerDay == nil || !overview.Range.LatestTriggerDay.Equal(day1) {
		t.Fatalf("unexpected latest trigger day: %+v", overview.Range)
	}
	if overview.Range.EarliestTriggerDay == nil || !overview.Range.EarliestTriggerDay.Equal(day2) {
		t.Fatalf("unexpected earliest trigger day: %+v", overview.Range)
	}
}

func TestRepositoryListAlertHistoryReturnsLatestFirst(t *testing.T) {
	database, err := db.Connect(config.DatabaseConfig{Driver: "sqlite3", DSN: "file:repo-alert-history-test?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RunMigrations(database, "../../migrations", "up"); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database)

	if err := repo.CreateAlertHistory(model.AlertHistory{Channel: "webhook", Target: "https://a.example", JobID: 1, JobDesc: "first", LogID: 11, ExecutorAddress: "http://executor-a", HandleCode: 500, HandleMsg: "first failed", Status: "sent", ResponseBody: "ok"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateAlertHistory(model.AlertHistory{Channel: "dingtalk", Target: "https://b.example", JobID: 2, JobDesc: "second", LogID: 22, ExecutorAddress: "http://executor-b", HandleCode: 200, HandleMsg: "second ok", Status: "queued", ResponseBody: "accepted"}); err != nil {
		t.Fatal(err)
	}

	rows, err := repo.ListAlertHistory()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("unexpected alert history rows: %+v", rows)
	}
	if rows[0].Channel != "dingtalk" || rows[0].Target != "https://b.example" || rows[0].JobID != 2 || rows[0].LogID != 22 || rows[0].HandleCode != 200 || rows[0].HandleMsg != "second ok" || rows[0].Status != "queued" || rows[0].ResponseBody != "accepted" {
		t.Fatalf("unexpected latest alert row: %+v", rows[0])
	}
	if rows[1].Channel != "webhook" || rows[1].Target != "https://a.example" || rows[1].JobID != 1 || rows[1].LogID != 11 || rows[1].HandleCode != 500 || rows[1].HandleMsg != "first failed" || rows[1].Status != "sent" || rows[1].ResponseBody != "ok" {
		t.Fatalf("unexpected first alert row: %+v", rows[1])
	}
}

func TestRepositoryMigrationCreatesCompatibilityIndexes(t *testing.T) {
	database, err := db.Connect(config.DatabaseConfig{Driver: "sqlite3", DSN: "file:repo-index-test?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RunMigrations(database, "../../migrations", "up"); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database)

	assertIndexExists(t, repo, "idx_xxl_job_log_report_day")
	assertIndexExists(t, repo, "idx_xxl_job_log_glue_job")
	assertIndexExists(t, repo, "idx_audit_log_actor_time")
}

func assertIndexExists(t *testing.T, repo *Repository, name string) {
	t.Helper()
	var count int
	if err := repo.db.Get(&count, `SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name = ?`, name); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected index %s to exist, got count=%d", name, count)
	}
}

func assertReportCounts(t *testing.T, repo *Repository, running int, success int, fail int) {
	t.Helper()
	reports, err := repo.ListReports()
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 {
		t.Fatalf("want one report row, got %+v", reports)
	}
	if reports[0].RunningCount != running || reports[0].SucCount != success || reports[0].FailCount != fail {
		t.Fatalf("unexpected report counts: got running=%d success=%d fail=%d, want running=%d success=%d fail=%d", reports[0].RunningCount, reports[0].SucCount, reports[0].FailCount, running, success, fail)
	}
}
