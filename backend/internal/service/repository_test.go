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
