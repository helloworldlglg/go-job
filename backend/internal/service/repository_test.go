package service

import (
	"testing"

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
