package admin

import (
	"log/slog"
	"os"
	"testing"

	"github.com/qingfang/go-job/backend/internal/config"
)

func TestNewAppSeedsConfiguredAdmin(t *testing.T) {
	cfg := config.Config{
		Env: "test",
		HTTP: config.HTTPConfig{
			Addr: ":0",
		},
		Database: config.DatabaseConfig{
			Driver: "sqlite3",
			DSN:    "file:admin-app-test?mode=memory&cache=shared",
		},
		Security: config.SecurityConfig{
			JWTSecret: "secret",
		},
		Admin: config.AdminConfig{
			Username: "compose-admin",
			Password: "compose-pass-123",
		},
		Executor: config.ExecutorConfig{
			Token: "default_token",
		},
		Scheduler: config.SchedulerConfig{
			Enabled: false,
		},
	}

	app, err := NewApp(cfg, slog.New(slog.NewTextHandler(os.Stdout, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Shutdown()

	status, body := postJSON(app, "/api/auth/login", `{"username":"compose-admin","password":"compose-pass-123"}`)
	if status != 200 {
		t.Fatalf("expected configured admin login to succeed, got status=%d body=%s", status, body)
	}
}
