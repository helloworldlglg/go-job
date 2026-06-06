package integration

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/qingfang/go-job/backend/internal/admin"
	"github.com/qingfang/go-job/backend/internal/config"
)

func TestAdminLoginAndProtectedAPI(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}

	req, _ := http.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"admin","password":"admin123"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200 got %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, "/api/jobs", nil)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("want unauthorized without token got %d", resp.StatusCode)
	}
}

func TestExecutorRegistryRequiresToken(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPost, "/api/executor/registry", strings.NewReader(`{"registryKey":"sample","registryValue":"http://127.0.0.1:9999"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("want 401 got %d", resp.StatusCode)
	}
}

func testConfig() config.Config {
	cfg := config.Load()
	cfg.Database.Driver = "sqlite3"
	cfg.Database.DSN = "file:test-go-job?mode=memory&cache=shared"
	cfg.Security.JWTSecret = "test-secret"
	cfg.Executor.Token = "test-token"
	return cfg
}
