package integration

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/qingfang/go-job/backend/internal/admin"
	"github.com/qingfang/go-job/backend/internal/config"
)

var testDBSeq int64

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

func TestAuthenticatedAdminSurfaces(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	for _, path := range []string{"/api/users", "/api/logs", "/api/reports"} {
		req, _ := http.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: want 200 got %d", path, resp.StatusCode)
		}
	}
	req, _ := http.NewRequest(http.MethodPost, "/api/profile/password", strings.NewReader(`{"password":"new-password"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("change password: want 200 got %d", resp.StatusCode)
	}
}

func TestJobLifecycleActions(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"demo-executor","title":"Demo Executor","addressType":0}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"demo job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"demoHandler"}`)

	for _, path := range []string{"/api/jobs/1/start", "/api/jobs/1/trigger", "/api/jobs/1/stop"} {
		postJSON(t, app, token, path, `{}`)
	}
	logID := latestLogID(t, app, token)
	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("/api/logs/%d/rolling", logID), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rolling log: want 200 got %d", resp.StatusCode)
	}
	req, _ = http.NewRequest(http.MethodDelete, "/api/jobs/1", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete job: want 200 got %d", resp.StatusCode)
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
	cfg.Database.DSN = fmt.Sprintf("file:test-go-job-%d?mode=memory&cache=shared", atomic.AddInt64(&testDBSeq, 1))
	cfg.Security.JWTSecret = "test-secret"
	cfg.Executor.Token = "test-token"
	return cfg
}

func loginToken(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"admin","password":"admin123"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Token == "" {
		t.Fatal("empty token")
	}
	return body.Data.Token
}

func postJSON(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string, path string, body string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: want 200 got %d", path, resp.StatusCode)
	}
}

func latestLogID(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string) int64 {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, "/api/logs", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data []struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data) == 0 {
		t.Fatal("empty logs")
	}
	return body.Data[0].ID
}
