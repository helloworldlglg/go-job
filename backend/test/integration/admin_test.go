package integration

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/qingfang/go-job/backend/internal/admin"
	"github.com/qingfang/go-job/backend/internal/auth"
	"github.com/qingfang/go-job/backend/internal/config"
)

var testDBSeq int64
var csrfByToken sync.Map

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
	var unauthorizedBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&unauthorizedBody); err != nil {
		t.Fatal(err)
	}
	if unauthorizedBody.Code != 401 || unauthorizedBody.Msg != "未登录或会话已过期" {
		t.Fatalf("unexpected protected api unauthorized response: %+v", unauthorizedBody)
	}
}

func TestAdminLoginRejectsInvalidCredentialsAndBadPayload(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}

	req, _ := http.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"admin","password":"wrong-password"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid login: want 401 got %d", resp.StatusCode)
	}
	var invalidCredsBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&invalidCredsBody); err != nil {
		t.Fatal(err)
	}
	if invalidCredsBody.Code != 401 || invalidCredsBody.Msg != "用户名或密码错误" {
		t.Fatalf("unexpected invalid login response: %+v", invalidCredsBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{`))
	req.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid login payload: want 400 got %d", resp.StatusCode)
	}
	var invalidPayloadBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&invalidPayloadBody); err != nil {
		t.Fatal(err)
	}
	if invalidPayloadBody.Code != 400 || invalidPayloadBody.Msg != "请求格式错误" {
		t.Fatalf("unexpected invalid login payload response: %+v", invalidPayloadBody)
	}
}

func TestAuthenticatedAdminSurfaces(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, "/api/me", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("/api/me without auth: want 401 got %d", resp.StatusCode)
	}
	var unauthorizedMeBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&unauthorizedMeBody); err != nil {
		t.Fatal(err)
	}
	if unauthorizedMeBody.Code != 401 || unauthorizedMeBody.Msg != "未登录或会话已过期" {
		t.Fatalf("unexpected /api/me unauthorized response: %+v", unauthorizedMeBody)
	}

	for _, path := range []string{"/api/logs", "/api/reports"} {
		req, _ = http.NewRequest(http.MethodGet, path, nil)
		resp, err = app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s without auth: want 401 got %d", path, resp.StatusCode)
		}
		var unauthorizedBody struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&unauthorizedBody); err != nil {
			t.Fatal(err)
		}
		if unauthorizedBody.Code != 401 || unauthorizedBody.Msg != "未登录或会话已过期" {
			t.Fatalf("unexpected unauthorized response for %s: %+v", path, unauthorizedBody)
		}
	}

	token := loginToken(t, app)
	req, _ = http.NewRequest(http.MethodGet, "/api/me", nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/me: want 200 got %d", resp.StatusCode)
	}
	var meBody struct {
		Code int `json:"code"`
		Data struct {
			Username   string `json:"username"`
			Role       int    `json:"role"`
			Permission string `json:"permission"`
			CSRFToken  string `json:"csrfToken"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&meBody); err != nil {
		t.Fatal(err)
	}
	if meBody.Code != 200 || meBody.Data.Username != "admin" || meBody.Data.Role != 1 || meBody.Data.CSRFToken == "" {
		t.Fatalf("unexpected /api/me response: %+v", meBody)
	}

	for _, path := range []string{"/api/users", "/api/logs", "/api/reports"} {
		req, _ = http.NewRequest(http.MethodGet, path, nil)
		setAuthHeaders(req, token)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: want 200 got %d", path, resp.StatusCode)
		}
	}
	req, _ = http.NewRequest(http.MethodPost, "/api/profile/password", strings.NewReader(`{"password":"new-password"}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("change password: want 200 got %d", resp.StatusCode)
	}
}

func TestLegacyLoginAliasAcceptsUserNameAndSetsCookie(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}

	req, _ := http.NewRequest(http.MethodPost, "/auth/doLogin", strings.NewReader("userName=admin&password=admin123"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy login: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Token     string `json:"token"`
			CSRFToken string `json:"csrfToken"`
			User      struct {
				Username string `json:"username"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 200 || body.Data.Token == "" || body.Data.CSRFToken == "" || body.Data.User.Username != "admin" {
		t.Fatalf("unexpected legacy login response: %+v", body)
	}
	foundCookie := false
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "go_job_token" {
			foundCookie = true
			if cookie.Value == "" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
				t.Fatalf("legacy login cookie invalid: %+v", cookie)
			}
		}
	}
	if !foundCookie {
		t.Fatal("legacy login missing go_job_token cookie")
	}
}

func TestLegacyLogoutAliasClearsCookie(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/auth/doLogin")

	req, _ := http.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("modern logout without auth: want 401 got %d", resp.StatusCode)
	}
	var unauthorizedBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&unauthorizedBody); err != nil {
		t.Fatal(err)
	}
	if unauthorizedBody.Code != 401 || unauthorizedBody.Msg != "未登录或会话已过期" {
		t.Fatalf("unexpected modern logout unauthorized response: %+v", unauthorizedBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy logout: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Code int  `json:"code"`
		Data bool `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 200 || !body.Data {
		t.Fatalf("unexpected legacy logout response: %+v", body)
	}
	foundCookie := false
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "go_job_token" {
			foundCookie = true
			if cookie.Value != "" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
				t.Fatalf("legacy logout cookie not cleared: %+v", cookie)
			}
		}
	}
	if !foundCookie {
		t.Fatal("legacy logout missing go_job_token clearing cookie")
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
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("rolling log without auth: want 401 got %d", resp.StatusCode)
	}
	var unauthorizedBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&unauthorizedBody); err != nil {
		t.Fatal(err)
	}
	if unauthorizedBody.Code != 401 || unauthorizedBody.Msg != "未登录或会话已过期" {
		t.Fatalf("unexpected rolling log unauthorized response: %+v", unauthorizedBody)
	}

	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/logs/%d/rolling", logID), nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rolling log: want 200 got %d", resp.StatusCode)
	}
	req, _ = http.NewRequest(http.MethodDelete, "/api/jobs/1", nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete job: want 200 got %d", resp.StatusCode)
	}
}

func TestLegacyAdminPathAliases(t *testing.T) {
	var runCalled atomic.Int64
	var killCalled atomic.Int64
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/log" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"content":"legacy remote log","fromLineNum":1,"toLineNum":1,"end":true}`))
			return
		}
		if r.URL.Path == "/kill" {
			killCalled.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"msg":"legacy kill ok"}`))
			return
		}
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		runCalled.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"legacy trigger ok"}`))
	}))
	defer executor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/auth/doLogin")
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"legacy-executor","title":"Legacy Executor","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"legacy job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"legacyHandler"}`)

	assertListCount(t, app, token, "/jobgroup/pageList", 1)
	assertLegacyLoadGroup(t, app, token, "/jobgroup/loadById?id=1", "legacy-executor")
	assertLegacyError(t, app, token, http.MethodGet, "/jobgroup/loadById", "", http.StatusBadRequest, 400, "id 必填")
	assertListCount(t, app, token, "/jobinfo/pageList", 1)
	assertNextTriggerTimes(t, app, token, "/jobinfo/nextTriggerTime?scheduleType=CRON&scheduleConf=0/5%20*%20*%20*%20*%20%3F", 5)
	assertFixedRateNextTriggerTimes(t, app, token, "/jobinfo/nextTriggerTime?scheduleType=FIX_RATE&scheduleConf=10")
	assertNextTriggerTimes(t, app, token, "/jobinfo/nextTriggerTime?scheduleType=NONE&scheduleConf=", 0)
	assertLegacyError(t, app, token, http.MethodGet, "/jobinfo/nextTriggerTime?scheduleType=CRON&scheduleConf=bad-cron", "", http.StatusBadRequest, 400, "调度配置无效: cron requires 6 or 7 fields")
	assertLegacyError(t, app, token, http.MethodPost, "/jobinfo/remove", "", http.StatusBadRequest, 400, "id 必填")
	assertLegacyError(t, app, token, http.MethodPost, "/jobinfo/start", "", http.StatusBadRequest, 400, "id 必填")
	assertLegacyError(t, app, token, http.MethodPost, "/jobinfo/trigger", "", http.StatusBadRequest, 400, "id 必填")
	assertLegacyError(t, app, token, http.MethodPost, "/jobinfo/stop", "", http.StatusBadRequest, 400, "id 必填")
	postForm(t, app, token, csrfToken, "/jobinfo/start", "id=1")
	postForm(t, app, token, csrfToken, "/jobinfo/trigger", "id=1")
	postForm(t, app, token, csrfToken, "/jobinfo/stop", "id=1")

	if runCalled.Load() != 1 {
		t.Fatalf("legacy trigger should call executor once, got %d", runCalled.Load())
	}
	logID := latestLogID(t, app, token)
	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("/joblog/logDetailCat?logId=%d&fromLineNum=1", logID), nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy rolling log: want 200 got %d", resp.StatusCode)
	}
	var rollingBody struct {
		Code        int    `json:"code"`
		Content     string `json:"content"`
		FromLineNum int    `json:"fromLineNum"`
		ToLineNum   int    `json:"toLineNum"`
		End         bool   `json:"end"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rollingBody); err != nil {
		t.Fatal(err)
	}
	if rollingBody.Code != 200 || rollingBody.Content != "legacy remote log" || rollingBody.FromLineNum != 1 || rollingBody.ToLineNum != 1 || !rollingBody.End {
		t.Fatalf("unexpected legacy rolling log response: %+v", rollingBody)
	}
	assertLegacyError(t, app, token, http.MethodGet, "/joblog/logDetailCat", "", http.StatusBadRequest, 400, "logId 必填")
	assertLegacyError(t, app, token, http.MethodPost, "/joblog/logKill", "", http.StatusBadRequest, 400, "logId 必填")
	req, _ = http.NewRequest(http.MethodPost, "/joblog/logKill", strings.NewReader(fmt.Sprintf("id=%d", logID)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy logKill success: want 200 got %d", resp.StatusCode)
	}
	var killBody struct {
		Code       int    `json:"code"`
		LegacyData bool   `json:"legacyData"`
		Content    string `json:"content"`
		Msg        string `json:"msg"`
		Data       struct {
			Success bool   `json:"success"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&killBody); err != nil {
		t.Fatal(err)
	}
	if killBody.Code != 200 || !killBody.LegacyData || !killBody.Data.Success || killBody.Data.Summary != "人工终止: legacy kill ok" || killBody.Content != "人工终止: legacy kill ok" || killBody.Msg != "人工终止: legacy kill ok" {
		t.Fatalf("unexpected legacy logKill response: %+v", killBody)
	}
	if killCalled.Load() != 1 {
		t.Fatalf("legacy logKill should call executor once, got %d", killCalled.Load())
	}
	postJSON(t, app, token, "/api/job-groups", `{"appName":"local-kill-executor","title":"Local Kill Executor","addressType":0}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":2,"jobDesc":"local kill job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"localKillHandler"}`)
	postJSON(t, app, token, "/api/jobs/2/trigger", `{}`)
	assertLegacyError(t, app, token, http.MethodPost, fmt.Sprintf("/joblog/logKill?id=%d", latestLogID(t, app, token)), "", http.StatusBadRequest, 400, "日志缺少执行器地址")
	postForm(t, app, token, csrfToken, "/joblog/clearLog", "jobGroup=1&jobId=1&type=9")
	assertListCount(t, app, token, "/joblog/pageList", 1)
	assertListCount(t, app, token, "/joblog/pageList?jobId=1", 0)
	assertListCount(t, app, token, "/joblog/pageList?jobId=2", 1)

	req, _ = http.NewRequest(http.MethodGet, "/chartInfo", nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy chartInfo: want 200 got %d", resp.StatusCode)
	}
	var chartBody struct {
		Code int `json:"code"`
		Data []struct {
			RunningCount int `json:"runningCount"`
			SucCount     int `json:"sucCount"`
			FailCount    int `json:"failCount"`
		} `json:"data"`
		Content []struct {
			RunningCount int `json:"runningCount"`
			SucCount     int `json:"sucCount"`
			FailCount    int `json:"failCount"`
		} `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&chartBody); err != nil {
		t.Fatal(err)
	}
	if chartBody.Code != 200 || len(chartBody.Data) == 0 || len(chartBody.Content) != len(chartBody.Data) {
		t.Fatalf("unexpected legacy chartInfo response: %+v", chartBody)
	}
	for i, item := range chartBody.Data {
		if chartBody.Content[i] != item {
			t.Fatalf("legacy chartInfo content/data mismatch at %d: %+v != %+v", i, chartBody.Content[i], item)
		}
	}
}

func TestLegacyAdminWriteAliases(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/auth/doLogin")

	req, _ := http.NewRequest(http.MethodPost, "/jobgroup/save", strings.NewReader("{"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("legacy jobgroup save invalid json: want 400 got %d", resp.StatusCode)
	}
	var invalidGroupBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&invalidGroupBody); err != nil {
		t.Fatal(err)
	}
	if invalidGroupBody.Code != 400 || invalidGroupBody.Msg != "请求格式错误" {
		t.Fatalf("unexpected legacy jobgroup invalid json response: %+v", invalidGroupBody)
	}
	assertLegacyWriteOK(t, app, token, csrfToken, "/jobgroup/save", "appName=legacy-form-group&title=Legacy+Form+Group&addressType=0")
	assertListCount(t, app, token, "/api/job-groups", 1)

	assertLegacyWriteOK(t, app, token, csrfToken, "/jobgroup/update", "id=1&appName=legacy-form-group-updated&title=Legacy+Form+Group+Updated&addressType=1&addressList=http%3A%2F%2F127.0.0.1%3A9999")
	assertLegacyLoadGroup(t, app, token, "/jobgroup/loadById?id=1", "legacy-form-group-updated")

	assertLegacyWriteOK(t, app, token, csrfToken, "/jobinfo/add", "jobGroup=1&jobDesc=legacy+form+job&author=tester&scheduleType=CRON&scheduleConf=0%2F5+*+*+*+*+%3F&executorRouteStrategy=FIRST&executorHandler=legacyFormHandler")
	assertListCount(t, app, token, "/api/jobs", 1)

	assertLegacyWriteOK(t, app, token, csrfToken, "/jobinfo/update", "id=1&jobGroup=1&jobDesc=legacy+form+job+updated&author=tester2&scheduleType=CRON&scheduleConf=0%2F10+*+*+*+*+%3F&executorRouteStrategy=LAST&executorHandler=legacyFormHandlerUpdated")
	assertLegacyPage(t, app, token, "/jobinfo/pageList?jobDesc=updated&author=tester2&executorHandler=Updated&start=0&length=10", 1, 1)

	req, _ = http.NewRequest(http.MethodPost, "/jobcode/save", strings.NewReader("id=1&glueType=GLUE_SHELL&glueSource=echo+legacy+glue&glueRemark=legacy+save"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy jobcode save: want 200 got %d", resp.StatusCode)
	}
	var glueSaveBody struct {
		Code int  `json:"code"`
		Data bool `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&glueSaveBody); err != nil {
		t.Fatal(err)
	}
	if glueSaveBody.Code != 200 || !glueSaveBody.Data {
		t.Fatalf("unexpected legacy jobcode save response: %+v", glueSaveBody)
	}
	assertLegacyError(t, app, token, http.MethodPost, "/jobcode/save", "glueType=GLUE_SHELL&glueSource=echo+missing+id", http.StatusBadRequest, 400, "id 必填")
	assertGlueLatest(t, app, token, 1, "GLUE_SHELL", "echo legacy glue", "legacy save")

	assertLegacyWriteOK(t, app, token, csrfToken, "/user/add", "username=legacy-user&password=legacy123&role=0&permission=1")
	assertListCount(t, app, token, "/api/users", 2)
	assertLegacyError(t, app, token, http.MethodPost, "/user/add", "username=no-password&role=0&permission=1", http.StatusBadRequest, 400, "新增用户必须设置密码")

	assertLegacyWriteOK(t, app, token, csrfToken, "/user/update", "id=2&username=legacy-user&role=1&permission=")
	assertLegacyPage(t, app, token, "/user/pageList?username=legacy-user&role=1&start=0&length=10", 1, 1)
	assertLegacyError(t, app, token, http.MethodPost, "/jobgroup/update", "id=999&appName=missing-group&title=Missing+Group&addressType=0", http.StatusNotFound, 404, "资源不存在")

	assertLegacyWriteOK(t, app, token, csrfToken, "/jobinfo/remove", "id=1")
	assertListCount(t, app, token, "/api/jobs", 0)

	assertLegacyWriteOK(t, app, token, csrfToken, "/jobgroup/remove", "id=1")
	assertListCount(t, app, token, "/api/job-groups", 0)
}

func TestRollingLogFallsBackToLocalLineWindow(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"local-log-executor","title":"Local Log Executor","addressType":0}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"local log job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"localHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	logID := latestLogID(t, app, token)

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("/api/logs/%d/rolling?fromLineNum=2", logID), nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data struct {
			Content     string `json:"content"`
			FromLineNum int    `json:"fromLineNum"`
			ToLineNum   int    `json:"toLineNum"`
			End         bool   `json:"end"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Data.FromLineNum != 2 || body.Data.ToLineNum != 2 || body.Data.Content != "未找到可用执行器地址" || !body.Data.End {
		t.Fatalf("unexpected local rolling log chunk: %+v", body.Data)
	}

	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/logs/%d/rolling?fromLineNum=3", logID), nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Data.FromLineNum != 3 || body.Data.ToLineNum != 2 || body.Data.Content != "" || !body.Data.End {
		t.Fatalf("unexpected local rolling log tail: %+v", body.Data)
	}
}

func TestJobAdvancedFieldsPersistAndDefault(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"advanced-executor","title":"Advanced Executor","addressType":0}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"advanced job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","misfireStrategy":"FIRE_ONCE_NOW","executorRouteStrategy":"FAILOVER","executorHandler":"advancedHandler","executorParam":"{\"key\":\"value\"}","executorBlockStrategy":"DISCARD_LATER","executorTimeout":30,"executorFailRetryCount":2,"glueType":"GLUE_SHELL","childJobId":"2,3","alarmEmail":"ops@example.com"}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"default job","author":"tester","scheduleConf":"0/10 * * * * ?","executorHandler":"defaultHandler"}`)

	req, _ := http.NewRequest(http.MethodGet, "/api/jobs", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data []struct {
			JobDesc                string `json:"jobDesc"`
			ScheduleType           string `json:"scheduleType"`
			MisfireStrategy        string `json:"misfireStrategy"`
			ExecutorRouteStrategy  string `json:"executorRouteStrategy"`
			ExecutorParam          string `json:"executorParam"`
			ExecutorBlockStrategy  string `json:"executorBlockStrategy"`
			ExecutorTimeout        int    `json:"executorTimeout"`
			ExecutorFailRetryCount int    `json:"executorFailRetryCount"`
			GlueType               string `json:"glueType"`
			ChildJobID             string `json:"childJobId"`
			AlarmEmail             string `json:"alarmEmail"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data) != 2 {
		t.Fatalf("want 2 jobs got %+v", body.Data)
	}
	var advanced, defaulted struct {
		JobDesc                string `json:"jobDesc"`
		ScheduleType           string `json:"scheduleType"`
		MisfireStrategy        string `json:"misfireStrategy"`
		ExecutorRouteStrategy  string `json:"executorRouteStrategy"`
		ExecutorParam          string `json:"executorParam"`
		ExecutorBlockStrategy  string `json:"executorBlockStrategy"`
		ExecutorTimeout        int    `json:"executorTimeout"`
		ExecutorFailRetryCount int    `json:"executorFailRetryCount"`
		GlueType               string `json:"glueType"`
		ChildJobID             string `json:"childJobId"`
		AlarmEmail             string `json:"alarmEmail"`
	}
	for _, row := range body.Data {
		switch row.JobDesc {
		case "advanced job":
			advanced = row
		case "default job":
			defaulted = row
		}
	}
	if advanced.JobDesc != "advanced job" || advanced.MisfireStrategy != "FIRE_ONCE_NOW" || advanced.ExecutorRouteStrategy != "FAILOVER" || advanced.ExecutorBlockStrategy != "DISCARD_LATER" || advanced.ExecutorTimeout != 30 || advanced.ExecutorFailRetryCount != 2 || advanced.GlueType != "GLUE_SHELL" || advanced.ChildJobID != "2,3" || advanced.AlarmEmail != "ops@example.com" || advanced.ExecutorParam == "" {
		t.Fatalf("advanced fields not persisted: %+v", advanced)
	}
	if defaulted.ScheduleType != "CRON" || defaulted.MisfireStrategy != "DO_NOTHING" || defaulted.ExecutorRouteStrategy != "FIRST" || defaulted.ExecutorBlockStrategy != "SERIAL_EXECUTION" || defaulted.GlueType != "BEAN" {
		t.Fatalf("job defaults not applied: %+v", defaulted)
	}
}

func TestDeleteMissingJobReturnsNotFound(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRF(t, app)

	req, _ := http.NewRequest(http.MethodDelete, "/api/jobs/999", nil)
	setAuthHeaders(req, token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete missing job: want 404 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 404 || body.Msg != "资源不存在" {
		t.Fatalf("unexpected delete missing job body: %+v", body)
	}
}

func TestUpdateMissingJobReturnsNotFound(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"missing-job-update","title":"Missing Job Update","addressType":0}`)

	req, _ := http.NewRequest(http.MethodPost, "/api/jobs", strings.NewReader(`{"id":999,"jobGroup":1,"jobDesc":"missing job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"missingHandler"}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("update missing job: want 404 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 404 || body.Msg != "资源不存在" {
		t.Fatalf("unexpected update missing job body: %+v", body)
	}
}

func TestStartMissingJobReturnsNotFound(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)

	req, _ := http.NewRequest(http.MethodPost, "/api/jobs/999/start", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("start missing job: want 404 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 404 || body.Msg != "资源不存在" {
		t.Fatalf("unexpected start missing job body: %+v", body)
	}
}

func TestStopMissingJobReturnsNotFound(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)

	req, _ := http.NewRequest(http.MethodPost, "/api/jobs/999/stop", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("stop missing job: want 404 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 404 || body.Msg != "资源不存在" {
		t.Fatalf("unexpected stop missing job body: %+v", body)
	}
}

func TestJobDetailAndGluePermissions(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRF(t, app)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"job-access-allowed","title":"Job Access Allowed","addressType":0}`)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"job-access-blocked","title":"Job Access Blocked","addressType":0}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"allowed detail job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"allowedDetailHandler"}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":2,"jobDesc":"blocked detail job","author":"tester","scheduleType":"CRON","scheduleConf":"0/10 * * * * ?","executorHandler":"blockedDetailHandler"}`)
	postJSON(t, app, token, "/api/users", `{"username":"job-reader","password":"reader123","role":0,"permission":"1"}`)

	userToken := loginTokenWith(t, app, "job-reader", "reader123")

	req, _ := http.NewRequest(http.MethodGet, "/api/jobs/999", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing job detail: want 404 got %d", resp.StatusCode)
	}
	var missingBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&missingBody); err != nil {
		t.Fatal(err)
	}
	if missingBody.Code != 404 || missingBody.Msg != "资源不存在" {
		t.Fatalf("unexpected missing job detail response: %+v", missingBody)
	}

	req, _ = http.NewRequest(http.MethodGet, "/api/jobs/2", nil)
	setAuthHeaders(req, userToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user get blocked job detail: want 403 got %d", resp.StatusCode)
	}
	var forbiddenBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&forbiddenBody); err != nil {
		t.Fatal(err)
	}
	if forbiddenBody.Code != 403 || forbiddenBody.Msg != "无任务权限" {
		t.Fatalf("unexpected blocked job detail response: %+v", forbiddenBody)
	}

	req, _ = http.NewRequest(http.MethodGet, "/api/jobs/2/glue", nil)
	setAuthHeaders(req, userToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user get blocked glue detail: want 403 got %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&forbiddenBody); err != nil {
		t.Fatal(err)
	}
	if forbiddenBody.Code != 403 || forbiddenBody.Msg != "无任务权限" {
		t.Fatalf("unexpected blocked glue detail response: %+v", forbiddenBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/jobcode/save", strings.NewReader("id=2&glueType=GLUE_SHELL&glueSource=echo+blocked&glueRemark=blocked"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+userToken)
	req.Header.Set("X-CSRF-Token", csrfByTokenValue(t, userToken))
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user save blocked glue: want 403 got %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&forbiddenBody); err != nil {
		t.Fatal(err)
	}
	if forbiddenBody.Code != 403 || forbiddenBody.Msg != "无任务权限" {
		t.Fatalf("unexpected blocked glue save response: %+v", forbiddenBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/jobcode/save", strings.NewReader("jobId=1&glueType=GLUE_SHELL&glueSource=echo+legacy&glueRemark=legacy"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy save glue by jobId: want 200 got %d", resp.StatusCode)
	}
	var legacyBody struct {
		Code int  `json:"code"`
		Data bool `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&legacyBody); err != nil {
		t.Fatal(err)
	}
	if legacyBody.Code != 200 || !legacyBody.Data {
		t.Fatalf("unexpected legacy save glue by jobId response: %+v", legacyBody)
	}
	assertGlueLatest(t, app, token, 1, "GLUE_SHELL", "echo legacy", "legacy")
}

func TestJobAndNextTriggerValidation(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)

	assertLegacyError(t, app, token, http.MethodPost, "/jobinfo/trigger", "", http.StatusBadRequest, 400, "id 必填")
	assertLegacyError(t, app, token, http.MethodPost, "/jobinfo/start", "", http.StatusBadRequest, 400, "id 必填")
	assertLegacyError(t, app, token, http.MethodPost, "/jobinfo/stop", "", http.StatusBadRequest, 400, "id 必填")

	req, _ := http.NewRequest(http.MethodGet, "/api/jobs/next-trigger-times?scheduleType=CRON&scheduleConf=invalid-cron", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid next trigger cron: want 400 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 400 || !strings.HasPrefix(body.Msg, "调度配置无效:") {
		t.Fatalf("unexpected invalid next trigger response: %+v", body)
	}
}

func TestJobListFilters(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"filter-a","title":"Filter A","addressType":0}`)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"filter-b","title":"Filter B","addressType":0}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"daily order sync","author":"alice","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"orderSyncHandler"}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":2,"jobDesc":"billing cleanup","author":"bob","scheduleType":"CRON","scheduleConf":"0/10 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"billingCleanupHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/start", `{}`)

	assertListCount(t, app, token, "/api/jobs?jobGroup=1", 1)
	assertListCount(t, app, token, "/api/jobs?triggerStatus=1", 1)
	assertListCount(t, app, token, "/api/jobs?jobDesc=cleanup", 1)
	assertListCount(t, app, token, "/api/jobs?executorHandler=orderSync", 1)
	assertListCount(t, app, token, "/api/jobs?author=alice", 1)
	assertListCount(t, app, token, "/jobinfo/pageList?jobGroup=2&triggerStatus=0&jobDesc=billing&executorHandler=cleanup&author=bob", 1)
	assertListCount(t, app, token, "/jobinfo/pageList?jobGroup=1&triggerStatus=0", 0)
	assertLegacyPage(t, app, token, "/jobinfo/pageList?start=0&length=1", 2, 1)
	assertLegacyPage(t, app, token, "/jobinfo/pageList?jobGroup=2&start=0&length=10", 1, 1)
}

func TestLegacyPageListEnvelopes(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"legacy-page-a","title":"Legacy Page A","addressType":0}`)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"legacy-page-b","title":"Legacy Page B","addressType":0}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"legacy page job a","author":"alice","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"legacyPageA"}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":2,"jobDesc":"legacy page job b","author":"bob","scheduleType":"CRON","scheduleConf":"0/10 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"legacyPageB"}`)
	postJSON(t, app, token, "/api/users", `{"username":"legacy-operator","password":"operator123","role":0,"permission":"1"}`)
	postJSON(t, app, token, "/api/users", `{"username":"legacy-auditor","password":"auditor123","role":0,"permission":"2"}`)

	assertLegacyPage(t, app, token, "/jobgroup/pageList?start=0&length=1", 2, 1)
	assertLegacyPage(t, app, token, "/jobgroup/pageList?appname=page-b&title=Legacy%20Page%20B&start=0&length=10", 1, 1)
	assertLegacyPage(t, app, token, "/jobinfo/pageList?start=1&length=1", 2, 1)
	assertLegacyPage(t, app, token, "/jobinfo/pageList?jobGroup=2&executorHandler=PageB&start=0&length=10", 1, 1)
	assertLegacyPage(t, app, token, "/user/pageList?start=0&length=1", 3, 1)
	assertLegacyPage(t, app, token, "/user/pageList?username=auditor&role=0&start=0&length=10", 1, 1)

	assertGroupFieldValues(t, app, token, "/api/job-groups?appName=page-b", "appName", []string{"legacy-page-b"})
	assertGroupFieldValues(t, app, token, "/api/job-groups?appname=legacy-page", "appName", []string{"legacy-page-a", "legacy-page-b"})
	assertGroupFieldValues(t, app, token, "/api/job-groups?title=Page%20B", "title", []string{"Legacy Page B"})

	assertListCount(t, app, token, "/api/users?username=auditor", 1)
	assertListCount(t, app, token, "/api/users?role=1", 1)
	assertListCount(t, app, token, "/api/users?username=legacy&role=0", 2)
}

func TestLogListFilters(t *testing.T) {
	successExecutor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected success executor path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"success log"}`))
	}))
	defer successExecutor.Close()
	failedExecutor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected failed executor path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":500,"msg":"failed log"}`))
	}))
	defer failedExecutor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"log-filter-a","title":"Log Filter A","addressType":1,"addressList":%q}`, successExecutor.URL))
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"log-filter-b","title":"Log Filter B","addressType":1,"addressList":%q}`, failedExecutor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"success log job","author":"alice","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"successLogHandler"}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":2,"jobDesc":"failed log job","author":"bob","scheduleType":"CRON","scheduleConf":"0/10 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"failedLogHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	postJSON(t, app, token, "/api/jobs/2/trigger", `{}`)

	assertListCount(t, app, token, "/api/logs?jobGroup=1", 1)
	assertListCount(t, app, token, "/api/logs?jobId=2", 1)
	assertListCount(t, app, token, "/api/logs?logStatus=1", 1)
	assertListCount(t, app, token, "/api/logs?logStatus=2", 1)
	assertListCount(t, app, token, "/api/logs?triggerCode=200", 2)
	assertListCount(t, app, token, "/api/logs?handleCode=200", 1)
	assertListCount(t, app, token, "/api/logs?handleCode=500", 1)
	assertListCount(t, app, token, "/api/logs?executorHandler=success", 1)
	assertListCount(t, app, token, "/joblog/pageList?triggerCode=200&handleCode=500", 1)
	assertListCount(t, app, token, "/joblog/pageList?jobGroup=2&jobId=2&logStatus=2&executorHandler=failed", 1)
	assertListCount(t, app, token, "/joblog/pageList?jobGroup=1&logStatus=2", 0)
	assertLegacyPage(t, app, token, "/joblog/pageList?start=0&length=1", 2, 1)
	assertLegacyPage(t, app, token, "/joblog/pageList?start=1&length=1", 2, 1)
	assertLegacyPage(t, app, token, "/joblog/pageList?jobGroup=2&start=0&length=10", 1, 1)

	allLogsRange := fmt.Sprintf("%s - %s",
		time.Now().Add(-time.Hour).Format("2006-01-02 15:04:05"),
		time.Now().Add(time.Hour).Format("2006-01-02 15:04:05"))
	futureRange := fmt.Sprintf("%s - %s",
		time.Now().Add(24*time.Hour).Format("2006-01-02 15:04:05"),
		time.Now().Add(25*time.Hour).Format("2006-01-02 15:04:05"))
	assertListCount(t, app, token, "/api/logs?filterTime="+url.QueryEscape(allLogsRange), 2)
	assertListCount(t, app, token, "/joblog/pageList?filterTime="+url.QueryEscape(futureRange), 0)
}

func TestClearLogBoundaries(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/auth/doLogin")
	postJSON(t, app, token, "/api/job-groups", `{"appName":"clear-log-executor","title":"Clear Log Executor","addressType":0}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"clear one","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"clearOneHandler"}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"clear two","author":"tester","scheduleType":"CRON","scheduleConf":"0/10 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"clearTwoHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	postJSON(t, app, token, "/api/jobs/2/trigger", `{}`)

	assertListCount(t, app, token, "/api/logs", 2)
	assertLegacyError(t, app, token, http.MethodPost, "/joblog/clearLog", "jobGroup=1&jobId=1", http.StatusBadRequest, 400, "清理类型必填")
	req, _ := http.NewRequest(http.MethodPost, "/joblog/clearLog", strings.NewReader("jobGroup=1&jobId=1&type=99"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid clearLog type: want 400 got %d", resp.StatusCode)
	}
	assertListCount(t, app, token, "/api/logs", 2)

	req, _ = http.NewRequest(http.MethodPost, "/joblog/clearLog", strings.NewReader("jobGroup=1&jobId=1&type=9"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clearLog success: want 200 got %d", resp.StatusCode)
	}
	var successBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success  bool   `json:"success"`
			Affected int64  `json:"affected"`
			Summary  string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&successBody); err != nil {
		t.Fatal(err)
	}
	if successBody.Code != 200 || !successBody.Data.Success || successBody.Data.Affected != 1 || successBody.Data.Summary != "已清理 1 条日志" || successBody.Content != successBody.Data.Summary || successBody.Msg != successBody.Data.Summary {
		t.Fatalf("unexpected clearLog success response: %+v", successBody)
	}

	assertListCount(t, app, token, "/api/logs", 1)
	assertListCount(t, app, token, "/api/logs?jobId=1", 0)
	assertListCount(t, app, token, "/api/logs?jobId=2", 1)
}

func TestManualTriggerCallsExecutorRun(t *testing.T) {
	var runCalled atomic.Int64
	var logCalled atomic.Int64
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("XXL-JOB-ACCESS-TOKEN") != "test-token" {
			t.Fatalf("missing executor token")
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/log" {
			var req struct {
				LogID       int64 `json:"logId"`
				FromLineNum int   `json:"fromLineNum"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if req.LogID == 0 || req.FromLineNum != 1 {
				t.Fatalf("unexpected log param: %+v", req)
			}
			logCalled.Add(1)
			_, _ = w.Write([]byte(`{"code":200,"content":"remote executor log","fromLineNum":1,"toLineNum":1,"end":true}`))
			return
		}
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		var req struct {
			JobID                 int64  `json:"jobId"`
			ExecutorHandler       string `json:"executorHandler"`
			ExecutorBlockStrategy string `json:"executorBlockStrategy"`
			ExecutorTimeout       int    `json:"executorTimeout"`
			GlueType              string `json:"glueType"`
			LogID                 int64  `json:"logId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.JobID != 1 || req.ExecutorHandler != "demoHandler" || req.ExecutorBlockStrategy != "COVER_EARLY" || req.ExecutorTimeout != 7 || req.GlueType != "GLUE_PYTHON" || req.LogID == 0 {
			t.Fatalf("unexpected trigger param: %+v", req)
		}
		runCalled.Add(1)
		_, _ = w.Write([]byte(`{"code":200,"msg":"executor run ok"}`))
	}))
	defer executor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"demo-executor","title":"Demo Executor","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"demo job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"demoHandler","executorBlockStrategy":"COVER_EARLY","executorTimeout":7,"glueType":"GLUE_PYTHON"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	if runCalled.Load() != 1 {
		t.Fatalf("want executor /run called once, got %d", runCalled.Load())
	}
	logID := latestLogID(t, app, token)
	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("/api/logs/%d/rolling", logID), nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data struct {
			Content string `json:"content"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.Data.Content, "remote executor log") {
		t.Fatalf("rolling log missing remote executor result: %q", body.Data.Content)
	}
	if logCalled.Load() != 1 {
		t.Fatalf("want executor /log called once, got %d", logCalled.Load())
	}
}

func TestGlueSourceIsSavedAndSentToExecutor(t *testing.T) {
	var received struct {
		GlueType       string `json:"glueType"`
		GlueSource     string `json:"glueSource"`
		GlueUpdatetime int64  `json:"glueUpdatetime"`
	}
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"glue run ok"}`))
	}))
	defer executor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"glue-executor","title":"Glue Executor","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"glue job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"glueHandler","glueType":"GLUE_SHELL"}`)

	req, _ := http.NewRequest(http.MethodPost, "/api/jobs/1/glue", strings.NewReader(`{`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("save glue invalid payload: want 400 got %d", resp.StatusCode)
	}
	var invalidPayloadBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&invalidPayloadBody); err != nil {
		t.Fatal(err)
	}
	if invalidPayloadBody.Code != 400 || invalidPayloadBody.Msg != "请求格式错误" {
		t.Fatalf("unexpected save glue invalid payload response: %+v", invalidPayloadBody)
	}

	postJSON(t, app, token, "/api/jobs/1/glue", `{"glueType":"GLUE_SHELL","glueSource":"echo hello glue","glueRemark":"initial script"}`)
	postJSON(t, app, token, "/api/jobs/1/glue", `{"glueType":"GLUE_SHELL","glueSource":"echo hello glue v2","glueRemark":"second script"}`)

	req, _ = http.NewRequest(http.MethodGet, "/api/jobs/1/glue", nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	var glueBody struct {
		Data struct {
			JobID      int64  `json:"jobId"`
			GlueType   string `json:"glueType"`
			GlueSource string `json:"glueSource"`
			GlueRemark string `json:"glueRemark"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&glueBody); err != nil {
		t.Fatal(err)
	}
	if glueBody.Data.JobID != 1 || glueBody.Data.GlueType != "GLUE_SHELL" || glueBody.Data.GlueSource != "echo hello glue v2" || glueBody.Data.GlueRemark != "second script" {
		t.Fatalf("unexpected glue response: %+v", glueBody.Data)
	}
	req, _ = http.NewRequest(http.MethodGet, "/api/jobs/1/glue/history", nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	var historyBody struct {
		Data []struct {
			GlueSource string `json:"glueSource"`
			GlueRemark string `json:"glueRemark"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&historyBody); err != nil {
		t.Fatal(err)
	}
	if len(historyBody.Data) != 2 || historyBody.Data[0].GlueSource != "echo hello glue v2" || historyBody.Data[1].GlueSource != "echo hello glue" {
		t.Fatalf("unexpected glue history: %+v", historyBody.Data)
	}

	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	if received.GlueType != "GLUE_SHELL" || received.GlueSource != "echo hello glue v2" || received.GlueUpdatetime <= 0 {
		t.Fatalf("unexpected glue trigger param: %+v", received)
	}
}

func TestManualTriggerRetriesAndTriggersChildJob(t *testing.T) {
	var parentAttempts atomic.Int64
	var childAttempts atomic.Int64
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		var req struct {
			JobID           int64  `json:"jobId"`
			ExecutorHandler string `json:"executorHandler"`
			LogID           int64  `json:"logId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.ExecutorHandler {
		case "parentHandler":
			attempt := parentAttempts.Add(1)
			if attempt == 1 {
				_, _ = w.Write([]byte(`{"code":500,"msg":"parent failed once"}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":200,"msg":"parent recovered"}`))
		case "childHandler":
			childAttempts.Add(1)
			_, _ = w.Write([]byte(`{"code":200,"msg":"child ok"}`))
		default:
			t.Fatalf("unexpected handler: %+v", req)
		}
	}))
	defer executor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"retry-executor","title":"Retry Executor","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"parent job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"parentHandler","executorFailRetryCount":1,"childJobId":"2"}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"child job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"childHandler"}`)

	req, _ := http.NewRequest(http.MethodPost, "/api/jobs/1/trigger", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("trigger: want 200 got %d", resp.StatusCode)
	}
	var triggerBody struct {
		Data struct {
			LogID       int64   `json:"logId"`
			ChildLogIDs []int64 `json:"childLogIds"`
			Status      string  `json:"status"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&triggerBody); err != nil {
		t.Fatal(err)
	}
	if triggerBody.Data.Status != "handled" || triggerBody.Data.LogID == 0 || len(triggerBody.Data.ChildLogIDs) != 1 {
		t.Fatalf("unexpected trigger result: %+v", triggerBody.Data)
	}
	if parentAttempts.Load() != 2 || childAttempts.Load() != 1 {
		t.Fatalf("unexpected attempts parent=%d child=%d", parentAttempts.Load(), childAttempts.Load())
	}
	logs := listLogs(t, app, token)
	if len(logs) != 2 {
		t.Fatalf("want parent and child logs, got %+v", logs)
	}
	parentLog := logByJobID(t, logs, 1)
	childLog := logByJobID(t, logs, 2)
	if parentLog.HandleCode != 200 || !strings.Contains(parentLog.HandleMsg, "第1次执行失败: parent failed once") || !strings.Contains(parentLog.HandleMsg, "第2次执行成功: parent recovered") {
		t.Fatalf("unexpected parent log: %+v", parentLog)
	}
	if childLog.HandleCode != 200 || !strings.Contains(childLog.HandleMsg, "child ok") {
		t.Fatalf("unexpected child log: %+v", childLog)
	}
}

func TestManualTriggerFailureSendsAlertWebhook(t *testing.T) {
	alerts := make(chan struct {
		JobID       int64    `json:"jobId"`
		JobDesc     string   `json:"jobDesc"`
		LogID       int64    `json:"logId"`
		AlarmEmails []string `json:"alarmEmails"`
		HandleCode  int      `json:"handleCode"`
		HandleMsg   string   `json:"handleMsg"`
	}, 1)
	alertServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected alert method: %s", r.Method)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("unexpected alert content type: %s", r.Header.Get("Content-Type"))
		}
		var payload struct {
			JobID       int64    `json:"jobId"`
			JobDesc     string   `json:"jobDesc"`
			LogID       int64    `json:"logId"`
			AlarmEmails []string `json:"alarmEmails"`
			HandleCode  int      `json:"handleCode"`
			HandleMsg   string   `json:"handleMsg"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		alerts <- payload
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer alertServer.Close()

	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":500,"msg":"executor failed"}`))
	}))
	defer executor.Close()

	cfg := testConfig()
	cfg.Alert.WebhookURL = alertServer.URL
	app, err := admin.NewApp(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"alert-executor","title":"Alert Executor","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"alert job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"alertHandler","alarmEmail":"ops@example.com, dev@example.com"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)

	select {
	case payload := <-alerts:
		if payload.JobID != 1 || payload.JobDesc != "alert job" || payload.LogID == 0 || payload.HandleCode != 500 || !strings.Contains(payload.HandleMsg, "executor failed") {
			t.Fatalf("unexpected alert payload: %+v", payload)
		}
		if len(payload.AlarmEmails) != 2 || payload.AlarmEmails[0] != "ops@example.com" || payload.AlarmEmails[1] != "dev@example.com" {
			t.Fatalf("unexpected alert recipients: %+v", payload.AlarmEmails)
		}
	case <-time.After(time.Second):
		t.Fatal("alert webhook was not called")
	}
}

func TestAlertsAPIIncludesLegacyContentEnvelope(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/alerts/mock", `{"channel":"mock","target":"ops@example.com","jobId":7,"jobDesc":"alert item","logId":70,"executorAddress":"http://executor","handleCode":500,"handleMsg":"failed","status":"sent","responseBody":"ok"}`)

	req, _ := http.NewRequest(http.MethodGet, "/api/alerts", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("alerts list: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Code int `json:"code"`
		Data []struct {
			Channel string `json:"channel"`
			Target  string `json:"target"`
			JobID   int64  `json:"jobId"`
			LogID   int64  `json:"logId"`
		} `json:"data"`
		Content []struct {
			Channel string `json:"channel"`
			Target  string `json:"target"`
			JobID   int64  `json:"jobId"`
			LogID   int64  `json:"logId"`
		} `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 200 || len(body.Data) != 1 || len(body.Content) != 1 {
		t.Fatalf("unexpected alerts list body: %+v", body)
	}
	if body.Data[0] != body.Content[0] {
		t.Fatalf("alerts content/data mismatch: %+v != %+v", body.Content[0], body.Data[0])
	}
	if body.Data[0].Channel != "mock" || body.Data[0].Target != "ops@example.com" || body.Data[0].JobID != 7 || body.Data[0].LogID != 70 {
		t.Fatalf("unexpected alert payload: %+v", body.Data[0])
	}
}

func TestMockAlertAppliesDefaultsAndReturnsSummary(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)

	req, _ := http.NewRequest(http.MethodPost, "/api/alerts/mock", strings.NewReader(`{"target":"default@example.com","jobId":8,"jobDesc":"default alert","logId":80}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("mock alert: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 200 || !body.Data.Success || body.Data.Summary != "Mock 通知已记录" || body.Content != "Mock 通知已记录" || body.Msg != "Mock 通知已记录" {
		t.Fatalf("unexpected mock alert response: %+v", body)
	}

	listReq, _ := http.NewRequest(http.MethodGet, "/api/alerts", nil)
	setAuthHeaders(listReq, token)
	listResp, err := app.Test(listReq)
	if err != nil {
		t.Fatal(err)
	}
	var listBody struct {
		Data []struct {
			Channel string `json:"channel"`
			Status  string `json:"status"`
			Target  string `json:"target"`
			JobID   int64  `json:"jobId"`
			LogID   int64  `json:"logId"`
		} `json:"data"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&listBody); err != nil {
		t.Fatal(err)
	}
	if len(listBody.Data) != 1 || listBody.Data[0].Channel != "mock" || listBody.Data[0].Status != "sent" || listBody.Data[0].Target != "default@example.com" || listBody.Data[0].JobID != 8 || listBody.Data[0].LogID != 80 {
		t.Fatalf("unexpected mock alert persisted row: %+v", listBody.Data)
	}
}

func TestMockAlertRejectsInvalidPayload(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)

	req, _ := http.NewRequest(http.MethodPost, "/api/alerts/mock", strings.NewReader(`{`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("mock alert invalid payload: want 400 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 400 || body.Msg != "请求格式错误" {
		t.Fatalf("unexpected mock alert invalid payload response: %+v", body)
	}
}

func TestTestAlertReturnsSummaryAndPersistsHistory(t *testing.T) {
	alertServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected test alert method: %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer alertServer.Close()

	cfg := testConfig()
	cfg.Alert.WebhookURL = alertServer.URL
	app, err := admin.NewApp(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)

	req, _ := http.NewRequest(http.MethodPost, "/api/alerts/test", strings.NewReader(`{"channel":"webhook","target":"`+alertServer.URL+`"}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("test alert: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 200 || !body.Data.Success || body.Data.Summary != "测试通知已发送" || body.Content != "测试通知已发送" || body.Msg != "测试通知已发送" {
		t.Fatalf("unexpected test alert response: %+v", body)
	}

	listReq, _ := http.NewRequest(http.MethodGet, "/api/alerts", nil)
	setAuthHeaders(listReq, token)
	listResp, err := app.Test(listReq)
	if err != nil {
		t.Fatal(err)
	}
	var listBody struct {
		Data []struct {
			Channel string `json:"channel"`
			Status  string `json:"status"`
			Target  string `json:"target"`
		} `json:"data"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&listBody); err != nil {
		t.Fatal(err)
	}
	if len(listBody.Data) != 1 || listBody.Data[0].Channel != "webhook" || listBody.Data[0].Status != "sent" || listBody.Data[0].Target != alertServer.URL {
		t.Fatalf("unexpected test alert persisted row: %+v", listBody.Data)
	}
}

func TestTestAlertUnsupportedChannelReturnsBadRequest(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)

	req, _ := http.NewRequest(http.MethodPost, "/api/alerts/test", strings.NewReader(`{"channel":"pagerduty","target":"https://example.com/hook"}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("test alert unsupported channel: want 400 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 400 || !strings.Contains(body.Msg, "测试发送失败: unsupported alert test channel: pagerduty") {
		t.Fatalf("unexpected unsupported channel response: %+v", body)
	}
}

func TestTestAlertRequiresChannelAndTarget(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)

	for _, tc := range []struct {
		name       string
		payload    string
		wantStatus int
		wantMsg    string
	}{
		{name: "missing channel", payload: `{"target":"https://example.com/hook"}`, wantStatus: http.StatusBadRequest, wantMsg: "channel 必填"},
		{name: "missing target", payload: `{"channel":"webhook"}`, wantStatus: http.StatusBadRequest, wantMsg: "target 必填"},
	} {
		req, _ := http.NewRequest(http.MethodPost, "/api/alerts/test", strings.NewReader(tc.payload))
		req.Header.Set("Content-Type", "application/json")
		setAuthHeaders(req, token)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != tc.wantStatus {
			t.Fatalf("%s: want %d got %d", tc.name, tc.wantStatus, resp.StatusCode)
		}
		var body struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Code != 400 || body.Msg != tc.wantMsg {
			t.Fatalf("%s: unexpected response: %+v", tc.name, body)
		}
	}
}

func TestManualTriggerWithoutExecutorReturnsNoExecutorSummary(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"no-executor","title":"No Executor","addressType":0}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"no executor job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"missingExecutorHandler"}`)

	req, _ := http.NewRequest(http.MethodPost, "/api/jobs/1/trigger", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("trigger without executor: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			LogID       int64   `json:"logId"`
			LogIDs      []int64 `json:"logIds"`
			ChildLogIDs []int64 `json:"childLogIds"`
			Status      string  `json:"status"`
			Summary     string  `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 200 || body.Data.Status != "no_executor" || body.Data.LogID == 0 || len(body.Data.LogIDs) != 1 || body.Data.Summary != "未找到可用执行器地址" || body.Content != "未找到可用执行器地址" || body.Msg != "未找到可用执行器地址" {
		t.Fatalf("unexpected no-executor trigger result: %+v", body)
	}
	if body.Data.ChildLogIDs != nil {
		t.Fatalf("no-executor trigger should not produce child logs: %+v", body.Data.ChildLogIDs)
	}
	logs := listLogs(t, app, token)
	logRow := logByJobID(t, logs, 1)
	if logRow.HandleCode != 500 || logRow.HandleMsg != "未找到可用执行器地址" {
		t.Fatalf("unexpected no-executor log row: %+v", logRow)
	}
}

func TestManualTriggerExecutorFailureReturnsFailedSummary(t *testing.T) {
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":500,"msg":"executor failed hard"}`))
	}))
	defer executor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"failed-executor","title":"Failed Executor","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"failed executor job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"failedExecutorHandler"}`)

	req, _ := http.NewRequest(http.MethodPost, "/api/jobs/1/trigger", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("trigger failed executor: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			LogID   int64   `json:"logId"`
			LogIDs  []int64 `json:"logIds"`
			Status  string  `json:"status"`
			Summary string  `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 200 || body.Data.Status != "failed" || body.Data.LogID == 0 || len(body.Data.LogIDs) != 1 || !strings.Contains(body.Data.Summary, "触发执行结果:") || !strings.Contains(body.Data.Summary, "failed") || body.Content != body.Data.Summary || body.Msg != body.Data.Summary {
		t.Fatalf("unexpected failed trigger result: %+v", body)
	}
	logs := listLogs(t, app, token)
	logRow := logByJobID(t, logs, 1)
	if logRow.HandleCode != 500 || !strings.Contains(logRow.HandleMsg, "executor failed hard") {
		t.Fatalf("unexpected failed trigger log row: %+v", logRow)
	}
}

func TestManualTriggerAsyncPathReturnsTriggeredBeforeCompletion(t *testing.T) {
	blocker := make(chan struct{})
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		<-blocker
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"delayed ok"}`))
	}))
	defer executor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"async-executor","title":"Async Executor","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"async trigger job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"asyncTriggerHandler"}`)

	req, _ := http.NewRequest(http.MethodPost, "/api/jobs/1/trigger", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("trigger async path: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			LogID   int64   `json:"logId"`
			LogIDs  []int64 `json:"logIds"`
			Status  string  `json:"status"`
			Summary string  `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 200 || body.Data.Status != "triggered" || body.Data.LogID == 0 || len(body.Data.LogIDs) != 1 || body.Content != "" || body.Msg != "" {
		t.Fatalf("unexpected async trigger response: %+v", body)
	}
	close(blocker)
}

func TestManualTriggerAsyncBroadcastReturnsTriggeredBeforeCompletion(t *testing.T) {
	blocker := make(chan struct{})
	firstExecutor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected first executor path: %s", r.URL.Path)
		}
		<-blocker
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"first ok"}`))
	}))
	defer firstExecutor.Close()
	secondExecutor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected second executor path: %s", r.URL.Path)
		}
		<-blocker
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"second ok"}`))
	}))
	defer secondExecutor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"async-broadcast","title":"Async Broadcast","addressType":1,"addressList":%q}`, firstExecutor.URL+","+secondExecutor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"async broadcast job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"SHARDING_BROADCAST","executorHandler":"asyncBroadcastHandler"}`)

	req, _ := http.NewRequest(http.MethodPost, "/api/jobs/1/trigger", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("trigger async broadcast path: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			LogID   int64   `json:"logId"`
			LogIDs  []int64 `json:"logIds"`
			Status  string  `json:"status"`
			Summary string  `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 200 || body.Data.Status != "triggered" || body.Data.LogID == 0 || len(body.Data.LogIDs) != 2 || body.Content != "" || body.Msg != "" || body.Data.Summary != "" {
		t.Fatalf("unexpected async broadcast trigger response: %+v", body)
	}
	close(blocker)
}

func TestClearLogsModernAPIIncludesSummaryEnvelope(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"modern-clear-log","title":"Modern Clear Log","addressType":0}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"modern clear one","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"modernClearOne"}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"modern clear two","author":"tester","scheduleType":"CRON","scheduleConf":"0/10 * * * * ?","executorHandler":"modernClearTwo"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	postJSON(t, app, token, "/api/jobs/2/trigger", `{}`)

	req, _ := http.NewRequest(http.MethodPost, "/api/logs/clear", strings.NewReader(`{"jobGroup":1,"jobId":2,"type":9}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear modern logs success: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success  bool   `json:"success"`
			Affected int64  `json:"affected"`
			Summary  string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 200 || !body.Data.Success || body.Data.Affected != 1 || body.Data.Summary != "已清理 1 条日志" || body.Content != body.Data.Summary || body.Msg != body.Data.Summary {
		t.Fatalf("unexpected modern clear response: %+v", body)
	}

	assertListCount(t, app, token, "/api/logs?jobId=1", 1)
	assertListCount(t, app, token, "/api/logs?jobId=2", 0)
}

func TestLogDetailAndRollingPermissions(t *testing.T) {
	successExecutor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/run":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"msg":"run ok"}`))
		case "/log":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"content":"remote line 1\nremote line 2","fromLineNum":1,"toLineNum":2,"end":true}`))
		default:
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
	}))
	defer successExecutor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"log-allowed","title":"Log Allowed","addressType":1,"addressList":%q}`, successExecutor.URL))
	postJSON(t, app, token, "/api/job-groups", `{"appName":"log-blocked","title":"Log Blocked","addressType":0}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"allowed log job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"allowedLogHandler"}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":2,"jobDesc":"blocked log job","author":"tester","scheduleType":"CRON","scheduleConf":"0/10 * * * * ?","executorHandler":"blockedLogHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	postJSON(t, app, token, "/api/jobs/2/trigger", `{}`)
	postJSON(t, app, token, "/api/users", `{"username":"log-reader","password":"reader123","role":0,"permission":"1"}`)

	userToken := loginTokenWith(t, app, "log-reader", "reader123")
	logs := listLogs(t, app, token)
	if len(logs) < 2 {
		t.Fatalf("expected at least two logs, got %d", len(logs))
	}
	blockedLogID := logs[0].ID
	allowedLogID := logs[1].ID
	if logs[0].JobID == 1 {
		blockedLogID = logs[1].ID
		allowedLogID = logs[0].ID
	}

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("/api/logs/%d", blockedLogID), nil)
	setAuthHeaders(req, userToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user get blocked log detail: want 403 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 403 || body.Msg != "无执行器权限" {
		t.Fatalf("unexpected blocked log detail response: %+v", body)
	}

	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/logs/%d/rolling", blockedLogID), nil)
	setAuthHeaders(req, userToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user rolling blocked log: want 403 got %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 403 || body.Msg != "无执行器权限" {
		t.Fatalf("unexpected blocked rolling log response: %+v", body)
	}

	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/logs/%d/rolling?fromLineNum=0", allowedLogID), nil)
	setAuthHeaders(req, userToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("allowed rolling log: want 200 got %d", resp.StatusCode)
	}
	var rollingBody struct {
		Code int `json:"code"`
		Data struct {
			FromLineNum int    `json:"fromLineNum"`
			ToLineNum   int    `json:"toLineNum"`
			Content     string `json:"content"`
			End         bool   `json:"end"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rollingBody); err != nil {
		t.Fatal(err)
	}
	if rollingBody.Code != 200 || rollingBody.Data.FromLineNum != 1 || rollingBody.Data.ToLineNum != 2 || rollingBody.Data.Content != "remote line 1\nremote line 2" || !rollingBody.Data.End {
		t.Fatalf("unexpected allowed rolling log response: %+v", rollingBody)
	}
}

func TestReportsAPIIncludesLegacyContentEnvelope(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)

	req, _ := http.NewRequest(http.MethodGet, "/api/reports", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reports list: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Code int `json:"code"`
		Data []struct {
			RunningCount int `json:"runningCount"`
			SucCount     int `json:"sucCount"`
			FailCount    int `json:"failCount"`
		} `json:"data"`
		Content []struct {
			RunningCount int `json:"runningCount"`
			SucCount     int `json:"sucCount"`
			FailCount    int `json:"failCount"`
		} `json:"content"`
		Meta struct {
			Summary struct {
				TotalCount int `json:"totalCount"`
			} `json:"summary"`
		} `json:"meta"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 200 || len(body.Content) != len(body.Data) {
		t.Fatalf("unexpected reports body: %+v", body)
	}
	for i, item := range body.Data {
		if body.Content[i] != item {
			t.Fatalf("reports content/data mismatch at %d: %+v != %+v", i, body.Content[i], item)
		}
	}
	if body.Meta.Summary.TotalCount != 0 {
		t.Fatalf("unexpected reports meta summary: %+v", body.Meta)
	}
}

func TestManualTriggerFailureRetriesAlertWebhook(t *testing.T) {
	var attempts atomic.Int64
	alerts := make(chan struct {
		JobID      int64  `json:"jobId"`
		HandleMsg  string `json:"handleMsg"`
		HandleCode int    `json:"handleCode"`
	}, 1)
	alertServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempt := attempts.Add(1)
		if attempt == 1 {
			http.Error(w, "temporary failure", http.StatusBadGateway)
			return
		}
		var payload struct {
			JobID      int64  `json:"jobId"`
			HandleMsg  string `json:"handleMsg"`
			HandleCode int    `json:"handleCode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		alerts <- payload
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer alertServer.Close()

	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":500,"msg":"retry alert executor failed"}`))
	}))
	defer executor.Close()

	cfg := testConfig()
	cfg.Alert.WebhookURL = alertServer.URL
	cfg.Alert.RetryCount = 1
	app, err := admin.NewApp(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"retry-alert-executor","title":"Retry Alert Executor","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"retry alert job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"retryAlertHandler","alarmEmail":"ops@example.com"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)

	select {
	case payload := <-alerts:
		if attempts.Load() != 2 || payload.JobID != 1 || payload.HandleCode != 500 || !strings.Contains(payload.HandleMsg, "retry alert executor failed") {
			t.Fatalf("unexpected retry alert attempts=%d payload=%+v", attempts.Load(), payload)
		}
	case <-time.After(time.Second):
		t.Fatal("alert webhook was not retried")
	}
}

func TestManualTriggerFailureSendsAlertEmail(t *testing.T) {
	smtpMessage, smtpAddr := startFakeSMTP(t)
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":500,"msg":"mail executor failed"}`))
	}))
	defer executor.Close()

	host, portText, _ := strings.Cut(smtpAddr, ":")
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testConfig()
	cfg.Alert.SMTPHost = host
	cfg.Alert.SMTPPort = port
	cfg.Alert.SMTPFrom = "noreply@example.com"
	app, err := admin.NewApp(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"mail-alert-executor","title":"Mail Alert Executor","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"mail alert job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"mailAlertHandler","alarmEmail":"ops@example.com;dev@example.com"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)

	select {
	case msg := <-smtpMessage:
		if !strings.Contains(msg, "RCPT TO:<ops@example.com>") || !strings.Contains(msg, "RCPT TO:<dev@example.com>") {
			t.Fatalf("unexpected smtp recipients/message: %s", msg)
		}
		if !strings.Contains(msg, "Subject: Go Job alert: mail alert job failed") || !strings.Contains(msg, "Content-Type: text/html; charset=UTF-8") || !strings.Contains(msg, "<table") || !strings.Contains(msg, "mail executor failed") {
			t.Fatalf("unexpected smtp body: %s", msg)
		}
	case <-time.After(time.Second):
		t.Fatal("alert email was not sent")
	}
}

func TestManualTriggerShardingBroadcastsAllExecutorAddresses(t *testing.T) {
	var firstCalled atomic.Int64
	var secondCalled atomic.Int64
	executor := func(counter *atomic.Int64, wantIndex int) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/run" {
				t.Fatalf("unexpected executor path: %s", r.URL.Path)
			}
			var req struct {
				ExecutorHandler string `json:"executorHandler"`
				BroadcastIndex  int    `json:"broadcastIndex"`
				BroadcastTotal  int    `json:"broadcastTotal"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if req.ExecutorHandler != "broadcastHandler" || req.BroadcastIndex != wantIndex || req.BroadcastTotal != 2 {
				t.Fatalf("unexpected broadcast param: %+v", req)
			}
			counter.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"msg":"broadcast ok"}`))
		}))
	}
	firstExecutor := executor(&firstCalled, 0)
	defer firstExecutor.Close()
	secondExecutor := executor(&secondCalled, 1)
	defer secondExecutor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"broadcast-executor","title":"Broadcast Executor","addressType":1,"addressList":%q}`, firstExecutor.URL+","+secondExecutor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"broadcast job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"SHARDING_BROADCAST","executorHandler":"broadcastHandler"}`)

	req, _ := http.NewRequest(http.MethodPost, "/api/jobs/1/trigger", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("trigger: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Data struct {
			LogID  int64   `json:"logId"`
			LogIDs []int64 `json:"logIds"`
			Status string  `json:"status"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Status != "broadcast_handled" || body.Data.LogID == 0 || len(body.Data.LogIDs) != 2 {
		t.Fatalf("unexpected broadcast result: %+v", body.Data)
	}
	if firstCalled.Load() != 1 || secondCalled.Load() != 1 {
		t.Fatalf("expected both executors called once, first=%d second=%d", firstCalled.Load(), secondCalled.Load())
	}
	logs := listLogs(t, app, token)
	if len(logs) != 2 {
		t.Fatalf("want two broadcast logs, got %+v", logs)
	}
	if !logAddressExists(logs, firstExecutor.URL) || !logAddressExists(logs, secondExecutor.URL) {
		t.Fatalf("broadcast logs missing executor addresses: %+v", logs)
	}
	for _, logRow := range logs {
		if !strings.Contains(logRow.HandleMsg, "广播分片结果:") {
			t.Fatalf("broadcast log missing summary: %+v", logRow)
		}
	}
}

func startFakeSMTP(t *testing.T) (<-chan string, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	messages := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		writeSMTPLine(writer, "220 go-job test smtp")
		var transcript strings.Builder
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			upper := strings.ToUpper(line)
			transcript.WriteString(line)
			transcript.WriteString("\n")
			switch {
			case strings.HasPrefix(upper, "EHLO") || strings.HasPrefix(upper, "HELO"):
				writeSMTPLine(writer, "250-localhost")
				writeSMTPLine(writer, "250 OK")
			case strings.HasPrefix(upper, "MAIL FROM:") || strings.HasPrefix(upper, "RCPT TO:"):
				writeSMTPLine(writer, "250 OK")
			case upper == "DATA":
				writeSMTPLine(writer, "354 End data with <CR><LF>.<CR><LF>")
				for {
					dataLine, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					dataLine = strings.TrimRight(dataLine, "\r\n")
					if dataLine == "." {
						break
					}
					transcript.WriteString(dataLine)
					transcript.WriteString("\n")
				}
				writeSMTPLine(writer, "250 OK")
			case upper == "QUIT":
				writeSMTPLine(writer, "221 Bye")
				messages <- transcript.String()
				return
			default:
				writeSMTPLine(writer, "250 OK")
			}
		}
	}()
	return messages, ln.Addr().String()
}

func writeSMTPLine(writer *bufio.Writer, line string) {
	_, _ = writer.WriteString(line + "\r\n")
	_ = writer.Flush()
}

func TestManualTriggerFailoverRoutesToHealthyExecutor(t *testing.T) {
	var unhealthyRunCalled atomic.Int64
	var healthyRunCalled atomic.Int64
	unhealthyExecutor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/beat":
			_, _ = w.Write([]byte(`{"code":500,"msg":"down"}`))
		case "/run":
			unhealthyRunCalled.Add(1)
			_, _ = w.Write([]byte(`{"code":500,"msg":"should not run"}`))
		default:
			t.Fatalf("unexpected unhealthy executor path: %s", r.URL.Path)
		}
	}))
	defer unhealthyExecutor.Close()
	healthyExecutor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/beat":
			_, _ = w.Write([]byte(`{"code":200,"msg":"ok"}`))
		case "/run":
			healthyRunCalled.Add(1)
			_, _ = w.Write([]byte(`{"code":200,"msg":"healthy run"}`))
		default:
			t.Fatalf("unexpected healthy executor path: %s", r.URL.Path)
		}
	}))
	defer healthyExecutor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"failover-executor","title":"Failover Executor","addressType":1,"addressList":%q}`, unhealthyExecutor.URL+","+healthyExecutor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"failover job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FAILOVER","executorHandler":"failoverHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)

	if unhealthyRunCalled.Load() != 0 || healthyRunCalled.Load() != 1 {
		t.Fatalf("unexpected failover run calls unhealthy=%d healthy=%d", unhealthyRunCalled.Load(), healthyRunCalled.Load())
	}
	logs := listLogs(t, app, token)
	if len(logs) != 1 || logs[0].ExecutorAddress != healthyExecutor.URL || logs[0].HandleCode != 200 {
		t.Fatalf("unexpected failover log: %+v", logs)
	}
}

func TestManualTriggerBusyoverRoutesToIdleExecutor(t *testing.T) {
	var busyRunCalled atomic.Int64
	var idleRunCalled atomic.Int64
	busyExecutor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/idleBeat":
			var req struct {
				JobID int64 `json:"jobId"`
				LogID int64 `json:"logId"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if req.JobID != 1 {
				t.Fatalf("unexpected idleBeat job id: %+v", req)
			}
			if req.LogID <= 0 {
				t.Fatalf("unexpected idleBeat log id: %+v", req)
			}
			_, _ = w.Write([]byte(`{"code":500,"msg":"busy"}`))
		case "/run":
			busyRunCalled.Add(1)
			_, _ = w.Write([]byte(`{"code":500,"msg":"should not run"}`))
		default:
			t.Fatalf("unexpected busy executor path: %s", r.URL.Path)
		}
	}))
	defer busyExecutor.Close()
	idleExecutor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/idleBeat":
			_, _ = w.Write([]byte(`{"code":200,"msg":"idle"}`))
		case "/run":
			idleRunCalled.Add(1)
			_, _ = w.Write([]byte(`{"code":200,"msg":"idle run"}`))
		default:
			t.Fatalf("unexpected idle executor path: %s", r.URL.Path)
		}
	}))
	defer idleExecutor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"busyover-executor","title":"Busyover Executor","addressType":1,"addressList":%q}`, busyExecutor.URL+","+idleExecutor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"busyover job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"BUSYOVER","executorHandler":"busyoverHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)

	if busyRunCalled.Load() != 0 || idleRunCalled.Load() != 1 {
		t.Fatalf("unexpected busyover run calls busy=%d idle=%d", busyRunCalled.Load(), idleRunCalled.Load())
	}
	logs := listLogs(t, app, token)
	if len(logs) != 1 || logs[0].ExecutorAddress != idleExecutor.URL || logs[0].HandleCode != 200 {
		t.Fatalf("unexpected busyover log: %+v", logs)
	}
}

func TestManualTriggerLeastFrequentlyUsedRoutesToLessUsedExecutor(t *testing.T) {
	var firstRunCalled atomic.Int64
	var secondRunCalled atomic.Int64
	firstExecutor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected first executor path: %s", r.URL.Path)
		}
		firstRunCalled.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"first run"}`))
	}))
	defer firstExecutor.Close()
	secondExecutor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected second executor path: %s", r.URL.Path)
		}
		secondRunCalled.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"second run"}`))
	}))
	defer secondExecutor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"lfu-executor","title":"LFU Executor","addressType":1,"addressList":%q}`, firstExecutor.URL+","+secondExecutor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"lfu job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"lfuHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	postJSON(t, app, token, "/api/jobs/1", `{"id":1,"jobGroup":1,"jobDesc":"lfu job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"LEAST_FREQUENTLY_USED","executorHandler":"lfuHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)

	if firstRunCalled.Load() != 2 || secondRunCalled.Load() != 1 {
		t.Fatalf("unexpected lfu run calls first=%d second=%d", firstRunCalled.Load(), secondRunCalled.Load())
	}
	logs := listLogs(t, app, token)
	if len(logs) == 0 || logs[0].ExecutorAddress != secondExecutor.URL {
		t.Fatalf("unexpected lfu latest log: %+v", logs)
	}
}

func TestManualTriggerLeastRecentlyUsedRoutesToOlderExecutor(t *testing.T) {
	var firstRunCalled atomic.Int64
	var secondRunCalled atomic.Int64
	firstExecutor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected first executor path: %s", r.URL.Path)
		}
		firstRunCalled.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"first run"}`))
	}))
	defer firstExecutor.Close()
	secondExecutor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected second executor path: %s", r.URL.Path)
		}
		secondRunCalled.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"second run"}`))
	}))
	defer secondExecutor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"lru-executor","title":"LRU Executor","addressType":1,"addressList":%q}`, firstExecutor.URL+","+secondExecutor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"lru job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"lruHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	postJSON(t, app, token, "/api/jobs/1", fmt.Sprintf(`{"id":1,"jobGroup":1,"jobDesc":"lru job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"lruHandler"}`))
	time.Sleep(1100 * time.Millisecond)
	postJSON(t, app, token, "/api/jobs/1", `{"id":1,"jobGroup":1,"jobDesc":"lru job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"LAST","executorHandler":"lruHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	postJSON(t, app, token, "/api/jobs/1", `{"id":1,"jobGroup":1,"jobDesc":"lru job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"LEAST_RECENTLY_USED","executorHandler":"lruHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)

	if firstRunCalled.Load() != 2 || secondRunCalled.Load() != 1 {
		t.Fatalf("unexpected lru run calls first=%d second=%d", firstRunCalled.Load(), secondRunCalled.Load())
	}
	logs := listLogs(t, app, token)
	if len(logs) == 0 || logs[0].ExecutorAddress != firstExecutor.URL {
		t.Fatalf("unexpected lru latest log: %+v", logs)
	}
}

func TestSchedulerTriggersRunningJob(t *testing.T) {
	var runCalled atomic.Int64
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		runCalled.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"scheduler run ok"}`))
	}))
	defer executor.Close()

	cfg := testConfig()
	cfg.Scheduler.Enabled = true
	app, err := admin.NewApp(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"scheduler-executor","title":"Scheduler Executor","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"scheduled job","author":"tester","scheduleType":"FIX_RATE","scheduleConf":"1","executorRouteStrategy":"FIRST","executorHandler":"scheduledHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/start", `{}`)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if runCalled.Load() > 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("scheduler did not call executor /run")
}

func TestSchedulerLimitsConcurrentTriggers(t *testing.T) {
	var active atomic.Int64
	var maxActive atomic.Int64
	var runCalled atomic.Int64
	release := make(chan struct{})
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		current := active.Add(1)
		for {
			observed := maxActive.Load()
			if current <= observed || maxActive.CompareAndSwap(observed, current) {
				break
			}
		}
		runCalled.Add(1)
		<-release
		active.Add(-1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"scheduler run ok"}`))
	}))
	defer executor.Close()
	defer close(release)

	cfg := testConfig()
	cfg.Scheduler.Enabled = true
	cfg.Scheduler.MaxConcurrentTriggers = 2
	app, err := admin.NewApp(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"limited-scheduler-executor","title":"Limited Scheduler Executor","addressType":1,"addressList":%q}`, executor.URL))
	for i := 0; i < 3; i++ {
		postJSON(t, app, token, "/api/jobs", fmt.Sprintf(`{"jobGroup":1,"jobDesc":"scheduled job %d","author":"tester","scheduleType":"FIX_RATE","scheduleConf":"1","executorRouteStrategy":"FIRST","executorHandler":"scheduledHandler%d"}`, i+1, i+1))
		postJSON(t, app, token, fmt.Sprintf("/api/jobs/%d/start", i+1), `{}`)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if active.Load() == 2 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if active.Load() != 2 {
		t.Fatalf("scheduler did not fill configured trigger slots, active=%d called=%d", active.Load(), runCalled.Load())
	}

	time.Sleep(1200 * time.Millisecond)
	if maxActive.Load() > 2 {
		t.Fatalf("scheduler exceeded trigger concurrency limit, max active=%d", maxActive.Load())
	}

	release <- struct{}{}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if runCalled.Load() >= 3 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("scheduler did not trigger queued due job after a slot was released, called=%d", runCalled.Load())
}

func TestNormalUserPermissions(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	adminToken := loginToken(t, app)
	postJSON(t, app, adminToken, "/api/job-groups", `{"appName":"allowed","title":"Allowed","addressType":0}`)
	postJSON(t, app, adminToken, "/api/job-groups", `{"appName":"blocked","title":"Blocked","addressType":0}`)
	postJSON(t, app, adminToken, "/api/jobs", `{"jobGroup":1,"jobDesc":"allowed job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"allowedHandler"}`)
	postJSON(t, app, adminToken, "/api/jobs", `{"jobGroup":2,"jobDesc":"blocked job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"blockedHandler"}`)
	postJSON(t, app, adminToken, "/api/users", `{"username":"operator","password":"operator123","role":0,"permission":"1"}`)

	userToken := loginTokenWith(t, app, "operator", "operator123")
	req, _ := http.NewRequest(http.MethodGet, "/api/users", nil)
	setAuthHeaders(req, userToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user list users: want 403 got %d", resp.StatusCode)
	}
	var listUsersForbiddenBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listUsersForbiddenBody); err != nil {
		t.Fatal(err)
	}
	if listUsersForbiddenBody.Code != 403 || listUsersForbiddenBody.Msg != "需要管理员权限" {
		t.Fatalf("unexpected normal user list users response: %+v", listUsersForbiddenBody)
	}
	req, _ = http.NewRequest(http.MethodGet, "/api/users/1", nil)
	setAuthHeaders(req, userToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user get user detail: want 403 got %d", resp.StatusCode)
	}
	var userDetailForbiddenBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&userDetailForbiddenBody); err != nil {
		t.Fatal(err)
	}
	if userDetailForbiddenBody.Code != 403 || userDetailForbiddenBody.Msg != "需要管理员权限" {
		t.Fatalf("unexpected normal user get user detail response: %+v", userDetailForbiddenBody)
	}
	assertListCount(t, app, userToken, "/api/job-groups", 1)
	assertListCount(t, app, userToken, "/api/jobs", 1)
	assertLegacyError(t, app, userToken, http.MethodGet, "/jobgroup/loadById?id=2", "", http.StatusForbidden, 403, "无执行器权限")
	postJSON(t, app, userToken, "/api/jobs/1/trigger", `{}`)
	req, _ = http.NewRequest(http.MethodPost, "/api/jobs/2/trigger", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, userToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user trigger forbidden job: want 403 got %d", resp.StatusCode)
	}
	var triggerForbiddenBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&triggerForbiddenBody); err != nil {
		t.Fatal(err)
	}
	if triggerForbiddenBody.Code != 403 || triggerForbiddenBody.Msg != "无任务权限" {
		t.Fatalf("unexpected normal user trigger forbidden job response: %+v", triggerForbiddenBody)
	}
	for _, path := range []string{"/api/jobs/2/start", "/api/jobs/2/stop"} {
		req, _ = http.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		setAuthHeaders(req, userToken)
		resp, err = app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s forbidden job: want 403 got %d", path, resp.StatusCode)
		}
		var forbiddenBody struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&forbiddenBody); err != nil {
			t.Fatal(err)
		}
		if forbiddenBody.Code != 403 || forbiddenBody.Msg != "无任务权限" {
			t.Fatalf("unexpected forbidden response for %s: %+v", path, forbiddenBody)
		}
	}
	assertLegacyError(t, app, userToken, http.MethodPost, "/jobinfo/trigger", "id=2", http.StatusForbidden, 403, "无任务权限")
	assertLegacyError(t, app, userToken, http.MethodPost, "/jobinfo/start", "id=2", http.StatusForbidden, 403, "无任务权限")
	assertLegacyError(t, app, userToken, http.MethodPost, "/jobinfo/stop", "id=2", http.StatusForbidden, 403, "无任务权限")
	assertLegacyError(t, app, userToken, http.MethodPost, "/jobinfo/remove", "id=2", http.StatusForbidden, 403, "无任务权限")
	assertLegacyError(t, app, userToken, http.MethodPost, "/jobcode/save", "id=2&glueType=GLUE_SHELL&glueSource=echo+blocked&glueRemark=blocked", http.StatusForbidden, 403, "无任务权限")
	req, _ = http.NewRequest(http.MethodDelete, "/api/job-groups/1", nil)
	setAuthHeaders(req, userToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user delete group: want 403 got %d", resp.StatusCode)
	}
	var deleteGroupForbiddenBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&deleteGroupForbiddenBody); err != nil {
		t.Fatal(err)
	}
	if deleteGroupForbiddenBody.Code != 403 || deleteGroupForbiddenBody.Msg != "需要管理员权限" {
		t.Fatalf("unexpected normal user delete group response: %+v", deleteGroupForbiddenBody)
	}
	assertLegacyError(t, app, userToken, http.MethodPost, "/joblog/clearLog", "jobGroup=2&jobId=2&type=9", http.StatusForbidden, 403, "无执行器权限")
}

func TestAdminCanDeleteUsers(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/api/auth/login")
	postJSON(t, app, token, "/api/users", `{"username":"operator","password":"operator123","role":0,"permission":"1"}`)
	postJSON(t, app, token, "/api/users", `{"username":"auditor","password":"auditor123","role":0,"permission":"2"}`)
	assertListCount(t, app, token, "/api/users", 3)

	req, _ := http.NewRequest(http.MethodDelete, "/api/users/2", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete user: want 200 got %d", resp.StatusCode)
	}
	assertListCount(t, app, token, "/api/users", 2)

	assertLegacyWriteOK(t, app, token, csrfToken, "/user/remove", "id=3")
	assertListCount(t, app, token, "/api/users", 1)

	req, _ = http.NewRequest(http.MethodPost, "/user/remove", strings.NewReader("id=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("legacy delete current user: want 400 got %d", resp.StatusCode)
	}
	var legacyDeleteCurrentUserBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&legacyDeleteCurrentUserBody); err != nil {
		t.Fatal(err)
	}
	if legacyDeleteCurrentUserBody.Code != 400 || legacyDeleteCurrentUserBody.Msg != "不能删除当前登录用户" {
		t.Fatalf("unexpected legacy delete current user response: %+v", legacyDeleteCurrentUserBody)
	}

	req, _ = http.NewRequest(http.MethodDelete, "/api/users/1", nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete current user: want 400 got %d", resp.StatusCode)
	}
}

func TestDeleteAndStartStopSuccessEnvelopes(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/api/auth/login")

	postJSON(t, app, token, "/api/users", `{"username":"delete-envelope-user","password":"deletepass123","role":0,"permission":"1"}`)
	req, _ := http.NewRequest(http.MethodDelete, "/api/users/2", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete user envelope: want 200 got %d", resp.StatusCode)
	}
	var deleteUserBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			ID      int64  `json:"id"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&deleteUserBody); err != nil {
		t.Fatal(err)
	}
	if deleteUserBody.Code != 200 || !deleteUserBody.Data.Success || deleteUserBody.Data.ID != 2 || deleteUserBody.Data.Summary != "用户已删除" || deleteUserBody.Content != "用户已删除" || deleteUserBody.Msg != "用户已删除" {
		t.Fatalf("unexpected delete user envelope: %+v", deleteUserBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/job-groups", strings.NewReader(`{"appName":"delete-envelope-group","title":"Delete Envelope Group","addressType":0}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create group for delete envelope: want 200 got %d", resp.StatusCode)
	}
	var createGroupBody struct {
		Data struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&createGroupBody); err != nil {
		t.Fatal(err)
	}
	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("/api/job-groups/%d", createGroupBody.Data.ID), nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete group envelope: want 200 got %d", resp.StatusCode)
	}
	var deleteGroupBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			ID      int64  `json:"id"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&deleteGroupBody); err != nil {
		t.Fatal(err)
	}
	if deleteGroupBody.Code != 200 || !deleteGroupBody.Data.Success || deleteGroupBody.Data.ID != createGroupBody.Data.ID || deleteGroupBody.Data.Summary != "执行器已删除" || deleteGroupBody.Content != "执行器已删除" || deleteGroupBody.Msg != "执行器已删除" {
		t.Fatalf("unexpected delete group envelope: %+v", deleteGroupBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/job-groups", strings.NewReader(`{"appName":"job-envelope-group","title":"Job Envelope Group","addressType":0}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create group for job envelope: want 200 got %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&createGroupBody); err != nil {
		t.Fatal(err)
	}
	req, _ = http.NewRequest(http.MethodPost, "/api/jobs", strings.NewReader(fmt.Sprintf(`{"jobGroup":%d,"jobDesc":"Job Envelope","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"jobEnvelopeHandler"}`, createGroupBody.Data.ID)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create job for start/stop/delete envelope: want 200 got %d", resp.StatusCode)
	}
	var createJobBody struct {
		Data struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&createJobBody); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name        string
		path        string
		wantStatus  string
		wantSummary string
	}{
		{name: "start", path: fmt.Sprintf("/api/jobs/%d/start", createJobBody.Data.ID), wantStatus: "started", wantSummary: "任务已启动"},
		{name: "stop", path: fmt.Sprintf("/api/jobs/%d/stop", createJobBody.Data.ID), wantStatus: "stopped", wantSummary: "任务已停止"},
	} {
		req, _ = http.NewRequest(http.MethodPost, tc.path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-CSRF-Token", csrfToken)
		resp, err = app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s job envelope: want 200 got %d", tc.name, resp.StatusCode)
		}
		var body struct {
			Code    int    `json:"code"`
			Content string `json:"content"`
			Msg     string `json:"msg"`
			Data    struct {
				ID      int64  `json:"id"`
				Status  string `json:"status"`
				Summary string `json:"summary"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Code != 200 || body.Data.ID != createJobBody.Data.ID || body.Data.Status != tc.wantStatus || body.Data.Summary != tc.wantSummary || body.Content != tc.wantSummary || body.Msg != tc.wantSummary {
			t.Fatalf("unexpected %s job envelope: %+v", tc.name, body)
		}
	}

	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("/api/jobs/%d", createJobBody.Data.ID), nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete job envelope: want 200 got %d", resp.StatusCode)
	}
	var deleteJobBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			ID      int64  `json:"id"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&deleteJobBody); err != nil {
		t.Fatal(err)
	}
	if deleteJobBody.Code != 200 || !deleteJobBody.Data.Success || deleteJobBody.Data.ID != createJobBody.Data.ID || deleteJobBody.Data.Summary != "任务已删除" || deleteJobBody.Content != "任务已删除" || deleteJobBody.Msg != "任务已删除" {
		t.Fatalf("unexpected delete job envelope: %+v", deleteJobBody)
	}
}

func TestDeleteMissingUserReturnsNotFound(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/api/auth/login")

	req, _ := http.NewRequest(http.MethodDelete, "/api/users/999", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete missing user: want 404 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 404 || body.Msg != "资源不存在" {
		t.Fatalf("unexpected delete missing user response: %+v", body)
	}

	req, _ = http.NewRequest(http.MethodPost, "/user/remove", strings.NewReader("id=999"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("legacy delete missing user: want 404 got %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 404 || body.Msg != "资源不存在" {
		t.Fatalf("unexpected legacy delete missing user response: %+v", body)
	}
}

func TestUserDetailMissingReturnsNotFound(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	req, _ := http.NewRequest(http.MethodGet, "/api/users/999", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("user detail missing: want 404 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 404 || body.Msg != "资源不存在" {
		t.Fatalf("unexpected missing user detail response: %+v", body)
	}
}

func TestAdminUserWriteValidation(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/api/auth/login")

	req, _ := http.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("create user invalid json: want 400 got %d", resp.StatusCode)
	}
	var invalidCreateBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&invalidCreateBody); err != nil {
		t.Fatal(err)
	}
	if invalidCreateBody.Code != 400 || invalidCreateBody.Msg != "请求格式错误" {
		t.Fatalf("unexpected create user invalid json response: %+v", invalidCreateBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{"username":"missing-password","role":0,"permission":"1"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("create user missing password: want 400 got %d", resp.StatusCode)
	}
	var missingPasswordBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&missingPasswordBody); err != nil {
		t.Fatal(err)
	}
	if missingPasswordBody.Code != 400 || missingPasswordBody.Msg != "新增用户必须设置密码" {
		t.Fatalf("unexpected create user missing password response: %+v", missingPasswordBody)
	}

	postJSON(t, app, token, "/api/users", `{"username":"writer","password":"writer123","role":0,"permission":"1"}`)
	req, _ = http.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("save user invalid json after existing row: want 400 got %d", resp.StatusCode)
	}
	var invalidUpdateBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&invalidUpdateBody); err != nil {
		t.Fatal(err)
	}
	if invalidUpdateBody.Code != 400 || invalidUpdateBody.Msg != "请求格式错误" {
		t.Fatalf("unexpected save user invalid json response: %+v", invalidUpdateBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/user/update", strings.NewReader("id=999&username=missing-user&role=0&permission=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("legacy update missing user: want 404 got %d", resp.StatusCode)
	}
	var missingUserBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&missingUserBody); err != nil {
		t.Fatal(err)
	}
	if missingUserBody.Code != 404 || missingUserBody.Msg != "资源不存在" {
		t.Fatalf("unexpected legacy update missing user response: %+v", missingUserBody)
	}
}

func TestAdminJobWriteValidation(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/api/auth/login")
	postJSON(t, app, token, "/api/job-groups", `{"appName":"job-write-group","title":"Job Write Group","addressType":0}`)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"blocked-job-group","title":"Blocked Job Group","addressType":0}`)
	postJSON(t, app, token, "/api/users", `{"username":"job-operator","password":"operator123","role":0,"permission":"1"}`)

	req, _ := http.NewRequest(http.MethodPost, "/api/jobs", strings.NewReader(`{`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("create job invalid json: want 400 got %d", resp.StatusCode)
	}
	var invalidJSONBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&invalidJSONBody); err != nil {
		t.Fatal(err)
	}
	if invalidJSONBody.Code != 400 || invalidJSONBody.Msg != "请求格式错误" {
		t.Fatalf("unexpected create job invalid json response: %+v", invalidJSONBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/jobs", strings.NewReader(`{"jobGroup":1,"jobDesc":"","author":"tester","scheduleConf":"","executorHandler":""}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("create job missing required fields: want 400 got %d", resp.StatusCode)
	}
	var missingFieldsBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&missingFieldsBody); err != nil {
		t.Fatal(err)
	}
	if missingFieldsBody.Code != 400 || missingFieldsBody.Msg != "任务描述、执行器、负责人、调度配置和 JobHandler 必填" {
		t.Fatalf("unexpected create job missing fields response: %+v", missingFieldsBody)
	}

	userToken := loginTokenWith(t, app, "job-operator", "operator123")
	userCSRFValue, ok := csrfByToken.Load(userToken)
	if !ok {
		t.Fatal("missing csrf token for job operator")
	}
	userCSRF, _ := userCSRFValue.(string)
	if userCSRF == "" {
		t.Fatal("empty csrf token for job operator")
	}
	req, _ = http.NewRequest(http.MethodPost, "/api/jobs", strings.NewReader(`{"jobGroup":2,"jobDesc":"blocked job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"blockedHandler"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+userToken)
	req.Header.Set("X-CSRF-Token", userCSRF)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user create blocked job: want 403 got %d", resp.StatusCode)
	}
	var forbiddenBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&forbiddenBody); err != nil {
		t.Fatal(err)
	}
	if forbiddenBody.Code != 403 || forbiddenBody.Msg != "无执行器权限" {
		t.Fatalf("unexpected normal user create blocked job response: %+v", forbiddenBody)
	}
}

func TestAdminGroupWriteValidation(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/api/auth/login")
	postJSON(t, app, token, "/api/users", `{"username":"group-operator","password":"operator123","role":0,"permission":"1"}`)

	req, _ := http.NewRequest(http.MethodPost, "/api/job-groups", strings.NewReader(`{`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("create group invalid json: want 400 got %d", resp.StatusCode)
	}
	var invalidJSONBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&invalidJSONBody); err != nil {
		t.Fatal(err)
	}
	if invalidJSONBody.Code != 400 || invalidJSONBody.Msg != "请求格式错误" {
		t.Fatalf("unexpected create group invalid json response: %+v", invalidJSONBody)
	}

	userToken := loginTokenWith(t, app, "group-operator", "operator123")
	userCSRFValue, ok := csrfByToken.Load(userToken)
	if !ok {
		t.Fatal("missing csrf token for group operator")
	}
	userCSRF, _ := userCSRFValue.(string)
	if userCSRF == "" {
		t.Fatal("empty csrf token for group operator")
	}
	req, _ = http.NewRequest(http.MethodPost, "/api/job-groups", strings.NewReader(`{"appName":"blocked-group","title":"Blocked Group","addressType":0}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+userToken)
	req.Header.Set("X-CSRF-Token", userCSRF)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user create group: want 403 got %d", resp.StatusCode)
	}
	var forbiddenBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&forbiddenBody); err != nil {
		t.Fatal(err)
	}
	if forbiddenBody.Code != 403 || forbiddenBody.Msg != "需要管理员权限" {
		t.Fatalf("unexpected normal user create group response: %+v", forbiddenBody)
	}
}

func TestAdminWriteSuccessEnvelopes(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/api/auth/login")

	req, _ := http.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{"username":"envelope-user","password":"userpass123","role":0,"permission":"1"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create user envelope: want 200 got %d", resp.StatusCode)
	}
	var userCreateBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success  bool   `json:"success"`
			ID       int64  `json:"id"`
			Username string `json:"username"`
			Summary  string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&userCreateBody); err != nil {
		t.Fatal(err)
	}
	if userCreateBody.Code != 200 || !userCreateBody.Data.Success || userCreateBody.Data.ID == 0 || userCreateBody.Data.Username != "envelope-user" || userCreateBody.Data.Summary != "用户已创建" || userCreateBody.Content != "用户已创建" || userCreateBody.Msg != "用户已创建" {
		t.Fatalf("unexpected create user envelope: %+v", userCreateBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/users", strings.NewReader(fmt.Sprintf(`{"id":%d,"username":"envelope-user","role":1,"permission":""}`, userCreateBody.Data.ID)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update user envelope: want 200 got %d", resp.StatusCode)
	}
	var userUpdateBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success  bool   `json:"success"`
			ID       int64  `json:"id"`
			Username string `json:"username"`
			Summary  string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&userUpdateBody); err != nil {
		t.Fatal(err)
	}
	if userUpdateBody.Code != 200 || !userUpdateBody.Data.Success || userUpdateBody.Data.ID != userCreateBody.Data.ID || userUpdateBody.Data.Username != "envelope-user" || userUpdateBody.Data.Summary != "用户已更新" || userUpdateBody.Content != "用户已更新" || userUpdateBody.Msg != "用户已更新" {
		t.Fatalf("unexpected update user envelope: %+v", userUpdateBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/job-groups", strings.NewReader(`{"appName":"envelope-group","title":"Envelope Group","addressType":0}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create group envelope: want 200 got %d", resp.StatusCode)
	}
	var groupCreateBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			ID      int64  `json:"id"`
			AppName string `json:"appName"`
			Title   string `json:"title"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&groupCreateBody); err != nil {
		t.Fatal(err)
	}
	if groupCreateBody.Code != 200 || !groupCreateBody.Data.Success || groupCreateBody.Data.ID == 0 || groupCreateBody.Data.AppName != "envelope-group" || groupCreateBody.Data.Title != "Envelope Group" || groupCreateBody.Data.Summary != "执行器已创建" || groupCreateBody.Content != "执行器已创建" || groupCreateBody.Msg != "执行器已创建" {
		t.Fatalf("unexpected create group envelope: %+v", groupCreateBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/job-groups", strings.NewReader(fmt.Sprintf(`{"id":%d,"appName":"envelope-group","title":"Envelope Group Updated","addressType":0}`, groupCreateBody.Data.ID)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update group envelope: want 200 got %d", resp.StatusCode)
	}
	var groupUpdateBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			ID      int64  `json:"id"`
			AppName string `json:"appName"`
			Title   string `json:"title"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&groupUpdateBody); err != nil {
		t.Fatal(err)
	}
	if groupUpdateBody.Code != 200 || !groupUpdateBody.Data.Success || groupUpdateBody.Data.ID != groupCreateBody.Data.ID || groupUpdateBody.Data.AppName != "envelope-group" || groupUpdateBody.Data.Title != "Envelope Group Updated" || groupUpdateBody.Data.Summary != "执行器已更新" || groupUpdateBody.Content != "执行器已更新" || groupUpdateBody.Msg != "执行器已更新" {
		t.Fatalf("unexpected update group envelope: %+v", groupUpdateBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/jobs", strings.NewReader(fmt.Sprintf(`{"jobGroup":%d,"jobDesc":"Envelope Job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"envelopeHandler"}`, groupCreateBody.Data.ID)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create job envelope: want 200 got %d", resp.StatusCode)
	}
	var jobCreateBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			ID      int64  `json:"id"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&jobCreateBody); err != nil {
		t.Fatal(err)
	}
	if jobCreateBody.Code != 200 || !jobCreateBody.Data.Success || jobCreateBody.Data.ID == 0 || jobCreateBody.Data.Summary != "任务已创建" || jobCreateBody.Content != "任务已创建" || jobCreateBody.Msg != "任务已创建" {
		t.Fatalf("unexpected create job envelope: %+v", jobCreateBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/jobs", strings.NewReader(fmt.Sprintf(`{"id":%d,"jobGroup":%d,"jobDesc":"Envelope Job Updated","author":"tester","scheduleType":"CRON","scheduleConf":"0/10 * * * * ?","executorHandler":"envelopeHandler"}`, jobCreateBody.Data.ID, groupCreateBody.Data.ID)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update job envelope: want 200 got %d", resp.StatusCode)
	}
	var jobUpdateBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			ID      int64  `json:"id"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&jobUpdateBody); err != nil {
		t.Fatal(err)
	}
	if jobUpdateBody.Code != 200 || !jobUpdateBody.Data.Success || jobUpdateBody.Data.ID != jobCreateBody.Data.ID || jobUpdateBody.Data.Summary != "任务已更新" || jobUpdateBody.Content != "任务已更新" || jobUpdateBody.Msg != "任务已更新" {
		t.Fatalf("unexpected update job envelope: %+v", jobUpdateBody)
	}
}

func TestSystemConfigAdminValidationAndPermissions(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/api/auth/login")
	postJSON(t, app, token, "/api/users", `{"username":"config-operator","password":"operator123","role":0,"permission":"1"}`)

	req, _ := http.NewRequest(http.MethodPost, "/api/system-config", strings.NewReader(`{"key":"feature.experimental","value":"on"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("save unsupported system config: want 400 got %d", resp.StatusCode)
	}
	var invalidKeyBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&invalidKeyBody); err != nil {
		t.Fatal(err)
	}
	if invalidKeyBody.Code != 400 || invalidKeyBody.Msg != "不支持的系统配置项" {
		t.Fatalf("unexpected unsupported system config response: %+v", invalidKeyBody)
	}

	userToken := loginTokenWith(t, app, "config-operator", "operator123")
	userCSRFValue, ok := csrfByToken.Load(userToken)
	if !ok {
		t.Fatal("missing csrf token for config operator")
	}
	userCSRF, _ := userCSRFValue.(string)
	if userCSRF == "" {
		t.Fatal("empty csrf token for config operator")
	}

	req, _ = http.NewRequest(http.MethodGet, "/api/system-config", nil)
	setAuthHeaders(req, userToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user list system config: want 403 got %d", resp.StatusCode)
	}
	var forbiddenBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&forbiddenBody); err != nil {
		t.Fatal(err)
	}
	if forbiddenBody.Code != 403 || forbiddenBody.Msg != "需要管理员权限" {
		t.Fatalf("unexpected normal user list system config response: %+v", forbiddenBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/system-config", strings.NewReader(`{"key":"executor.token","value":"blocked"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+userToken)
	req.Header.Set("X-CSRF-Token", userCSRF)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user save system config: want 403 got %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&forbiddenBody); err != nil {
		t.Fatal(err)
	}
	if forbiddenBody.Code != 403 || forbiddenBody.Msg != "需要管理员权限" {
		t.Fatalf("unexpected normal user save system config response: %+v", forbiddenBody)
	}
}

func TestSystemConfigReturnsRuntimeAndDatabaseEntries(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/api/auth/login")

	req, _ := http.NewRequest(http.MethodPost, "/api/system-config", strings.NewReader(`{"key":"executor.token","value":"persisted-token"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save system config: want 200 got %d", resp.StatusCode)
	}
	var saveBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			Key     string `json:"key"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&saveBody); err != nil {
		t.Fatal(err)
	}
	if saveBody.Code != 200 || !saveBody.Data.Success || saveBody.Data.Key != "executor.token" || saveBody.Data.Summary != "系统配置已保存，重启服务后生效" || saveBody.Content != saveBody.Data.Summary || saveBody.Msg != saveBody.Data.Summary {
		t.Fatalf("unexpected save system config response: %+v", saveBody)
	}

	req, _ = http.NewRequest(http.MethodGet, "/api/system-config", nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get system config: want 200 got %d", resp.StatusCode)
	}
	var listBody struct {
		Code int `json:"code"`
		Data []struct {
			Key       string      `json:"key"`
			Value     string      `json:"value"`
			Source    string      `json:"source"`
			CreatedAt interface{} `json:"createdAt"`
			UpdatedAt interface{} `json:"updatedAt"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listBody); err != nil {
		t.Fatal(err)
	}
	if listBody.Code != 200 {
		t.Fatalf("unexpected system config list response: %+v", listBody)
	}
	runtimeCount := 0
	databaseCount := 0
	for _, item := range listBody.Data {
		if item.Key != "executor.token" {
			continue
		}
		switch item.Source {
		case "runtime":
			runtimeCount++
			if item.CreatedAt != nil || item.UpdatedAt != nil {
				t.Fatalf("runtime system config timestamps should be null: %+v", item)
			}
		case "database":
			databaseCount++
			if item.Value != "persisted-token" {
				t.Fatalf("unexpected persisted system config value: %+v", item)
			}
			if item.CreatedAt == nil || item.UpdatedAt == nil {
				t.Fatalf("persisted system config timestamps should be set: %+v", item)
			}
		}
	}
	if runtimeCount != 1 || databaseCount != 1 {
		t.Fatalf("expected one runtime and one database executor.token entry, got runtime=%d database=%d body=%+v", runtimeCount, databaseCount, listBody.Data)
	}
}

func TestAlertsAdminPermissions(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/users", `{"username":"alert-operator","password":"operator123","role":0,"permission":"1"}`)

	userToken := loginTokenWith(t, app, "alert-operator", "operator123")
	userCSRFValue, ok := csrfByToken.Load(userToken)
	if !ok {
		t.Fatal("missing csrf token for alert operator")
	}
	userCSRF, _ := userCSRFValue.(string)
	if userCSRF == "" {
		t.Fatal("empty csrf token for alert operator")
	}

	req, _ := http.NewRequest(http.MethodGet, "/api/alerts", nil)
	setAuthHeaders(req, userToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("normal user list alerts: want 403 got %d", resp.StatusCode)
	}
	var forbiddenBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&forbiddenBody); err != nil {
		t.Fatal(err)
	}
	if forbiddenBody.Code != 403 || forbiddenBody.Msg != "需要管理员权限" {
		t.Fatalf("unexpected normal user list alerts response: %+v", forbiddenBody)
	}

	for _, tc := range []struct {
		name    string
		path    string
		payload string
	}{
		{name: "mock", path: "/api/alerts/mock", payload: `{"target":"ops@example.com","jobId":8,"jobDesc":"blocked alert","logId":80}`},
		{name: "test", path: "/api/alerts/test", payload: `{"channel":"webhook","target":"https://example.com/hook"}`},
	} {
		req, _ := http.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+userToken)
		req.Header.Set("X-CSRF-Token", userCSRF)
		resp, err = app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("normal user %s alerts endpoint: want 403 got %d", tc.name, resp.StatusCode)
		}
		if err := json.NewDecoder(resp.Body).Decode(&forbiddenBody); err != nil {
			t.Fatal(err)
		}
		if forbiddenBody.Code != 403 || forbiddenBody.Msg != "需要管理员权限" {
			t.Fatalf("unexpected normal user %s alerts response: %+v", tc.name, forbiddenBody)
		}
	}
}

func TestLegacyUserLoadRequiresAdmin(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/users", `{"username":"legacy-user-reader","password":"operator123","role":0,"permission":"1"}`)
	postJSON(t, app, token, "/api/users", `{"username":"legacy-user-target","password":"target123","role":0,"permission":"2"}`)

	userToken := loginTokenWith(t, app, "legacy-user-reader", "operator123")
	assertLegacyError(t, app, userToken, http.MethodGet, "/user/loadById?id=3", "", http.StatusForbidden, 403, "需要管理员权限")
}

func TestLegacyUserLoadRequiresID(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	assertLegacyError(t, app, token, http.MethodGet, "/user/loadById", "", http.StatusBadRequest, 400, "id 必填")
}

func TestLegacyUserRemoveRequiresAdmin(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/api/auth/login")
	postJSON(t, app, token, "/api/users", `{"username":"legacy-user-remover","password":"operator123","role":0,"permission":"1"}`)
	postJSON(t, app, token, "/api/users", `{"username":"legacy-user-victim","password":"victim123","role":0,"permission":"2"}`)

	userToken := loginTokenWith(t, app, "legacy-user-remover", "operator123")
	userCSRFValue, ok := csrfByToken.Load(userToken)
	if !ok {
		t.Fatal("missing csrf token for legacy user remover")
	}
	userCSRF, _ := userCSRFValue.(string)
	if userCSRF == "" {
		t.Fatal("empty csrf token for legacy user remover")
	}
	req, _ := http.NewRequest(http.MethodPost, "/user/remove", strings.NewReader("id=3"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+userToken)
	req.Header.Set("X-CSRF-Token", userCSRF)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("legacy user remove by normal user: want 403 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 403 || body.Msg != "需要管理员权限" {
		t.Fatalf("unexpected legacy user remove forbidden response: %+v", body)
	}

	req, _ = http.NewRequest(http.MethodPost, "/user/remove", strings.NewReader("id=3"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy user remove by admin: want 200 got %d", resp.StatusCode)
	}
}

func TestLegacyGroupRemoveRequiresAdmin(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/api/auth/login")
	postJSON(t, app, token, "/api/users", `{"username":"legacy-group-remover","password":"operator123","role":0,"permission":"1"}`)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"legacy-group-target","title":"Legacy Group Target","addressType":0}`)

	userToken := loginTokenWith(t, app, "legacy-group-remover", "operator123")
	userCSRFValue, ok := csrfByToken.Load(userToken)
	if !ok {
		t.Fatal("missing csrf token for legacy group remover")
	}
	userCSRF, _ := userCSRFValue.(string)
	if userCSRF == "" {
		t.Fatal("empty csrf token for legacy group remover")
	}
	req, _ := http.NewRequest(http.MethodPost, "/jobgroup/remove", strings.NewReader("id=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+userToken)
	req.Header.Set("X-CSRF-Token", userCSRF)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("legacy group remove by normal user: want 403 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 403 || body.Msg != "需要管理员权限" {
		t.Fatalf("unexpected legacy group remove forbidden response: %+v", body)
	}

	req, _ = http.NewRequest(http.MethodPost, "/jobgroup/remove", strings.NewReader("id=999"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("legacy group remove missing group: want 404 got %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 404 || body.Msg != "资源不存在" {
		t.Fatalf("unexpected legacy group remove missing response: %+v", body)
	}
}

func TestLegacyGroupLoadMissingReturnsNotFound(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	assertLegacyError(t, app, token, http.MethodGet, "/jobgroup/loadById?id=999", "", http.StatusNotFound, 404, "资源不存在")
}

func TestGroupDetailMissingReturnsNotFound(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	req, _ := http.NewRequest(http.MethodGet, "/api/job-groups/999", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("group detail missing: want 404 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 404 || body.Msg != "资源不存在" {
		t.Fatalf("unexpected missing group detail response: %+v", body)
	}
}

func TestDeleteMissingGroupReturnsNotFound(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	req, _ := http.NewRequest(http.MethodDelete, "/api/job-groups/999", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete missing group: want 404 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 404 || body.Msg != "资源不存在" {
		t.Fatalf("unexpected missing group delete response: %+v", body)
	}
}

func TestLegacyGroupWriteRequiresAdmin(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/users", `{"username":"legacy-group-writer","password":"operator123","role":0,"permission":"1"}`)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"legacy-group-owned","title":"Legacy Group Owned","addressType":0}`)

	userToken := loginTokenWith(t, app, "legacy-group-writer", "operator123")
	userCSRFValue, ok := csrfByToken.Load(userToken)
	if !ok {
		t.Fatal("missing csrf token for legacy group writer")
	}
	userCSRF, _ := userCSRFValue.(string)
	if userCSRF == "" {
		t.Fatal("empty csrf token for legacy group writer")
	}

	for _, tc := range []struct {
		name string
		path string
		body string
	}{
		{name: "save", path: "/jobgroup/save", body: "appName=blocked-group&title=Blocked+Group&addressType=0"},
		{name: "update", path: "/jobgroup/update", body: "id=1&appName=legacy-group-owned&title=Blocked+Update&addressType=0"},
	} {
		req, _ := http.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "Bearer "+userToken)
		req.Header.Set("X-CSRF-Token", userCSRF)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("legacy group %s by normal user: want 403 got %d", tc.name, resp.StatusCode)
		}
		var body struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Code != 403 || body.Msg != "需要管理员权限" {
			t.Fatalf("unexpected legacy group %s forbidden response: %+v", tc.name, body)
		}
	}
}

func TestLegacyUserWriteRequiresAdmin(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/users", `{"username":"legacy-user-writer","password":"operator123","role":0,"permission":"1"}`)
	postJSON(t, app, token, "/api/users", `{"username":"legacy-user-owned","password":"owned123","role":0,"permission":"2"}`)

	userToken := loginTokenWith(t, app, "legacy-user-writer", "operator123")
	userCSRFValue, ok := csrfByToken.Load(userToken)
	if !ok {
		t.Fatal("missing csrf token for legacy user writer")
	}
	userCSRF, _ := userCSRFValue.(string)
	if userCSRF == "" {
		t.Fatal("empty csrf token for legacy user writer")
	}

	for _, tc := range []struct {
		name string
		path string
		body string
	}{
		{name: "add", path: "/user/add", body: "username=blocked-user&password=blocked123&role=0&permission=1"},
		{name: "update", path: "/user/update", body: "id=2&username=legacy-user-owned&role=1&permission="},
	} {
		req, _ := http.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "Bearer "+userToken)
		req.Header.Set("X-CSRF-Token", userCSRF)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("legacy user %s by normal user: want 403 got %d", tc.name, resp.StatusCode)
		}
		var body struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Code != 403 || body.Msg != "需要管理员权限" {
			t.Fatalf("unexpected legacy user %s forbidden response: %+v", tc.name, body)
		}
	}
}

func TestLegacyPasswordChangeValidation(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/auth/doLogin")

	req, _ := http.NewRequest(http.MethodPost, "/api/profile/password", strings.NewReader(`{`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("change password invalid payload: want 400 got %d", resp.StatusCode)
	}
	var invalidPayloadBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&invalidPayloadBody); err != nil {
		t.Fatal(err)
	}
	if invalidPayloadBody.Code != 400 || invalidPayloadBody.Msg != "请求格式错误" {
		t.Fatalf("unexpected invalid password payload response: %+v", invalidPayloadBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/profile/password", strings.NewReader(`{"password":"short"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("change password short length: want 400 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 400 || body.Msg != "密码长度至少 8 位" {
		t.Fatalf("unexpected short password response: %+v", body)
	}
}

func TestLegacyStartStopTriggerSuccessEnvelopes(t *testing.T) {
	var runCalled atomic.Int64
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		runCalled.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"legacy trigger summary"}`))
	}))
	defer executor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/auth/doLogin")
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"legacy-start-stop-trigger","title":"Legacy Start Stop Trigger","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"legacy envelope job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"legacyEnvelopeHandler"}`)

	for _, tc := range []struct {
		name        string
		path        string
		wantSummary string
		wantStatus  string
	}{
		{name: "start", path: "/jobinfo/start", wantSummary: "任务已启动", wantStatus: "started"},
		{name: "trigger", path: "/jobinfo/trigger", wantSummary: "legacy trigger summary", wantStatus: "handled"},
		{name: "stop", path: "/jobinfo/stop", wantSummary: "任务已停止", wantStatus: "stopped"},
	} {
		req, _ := http.NewRequest(http.MethodPost, tc.path, strings.NewReader("id=1"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-CSRF-Token", csrfToken)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("legacy %s success: want 200 got %d", tc.name, resp.StatusCode)
		}
		var body struct {
			Code    int    `json:"code"`
			Content string `json:"content"`
			Msg     string `json:"msg"`
			Data    struct {
				ID      int64   `json:"id"`
				LogID   int64   `json:"logId"`
				LogIDs  []int64 `json:"logIds"`
				Status  string  `json:"status"`
				Summary string  `json:"summary"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Code != 200 || body.Data.ID != 1 || body.Data.Summary != tc.wantSummary || body.Content != tc.wantSummary || body.Msg != tc.wantSummary {
			t.Fatalf("unexpected legacy %s envelope: %+v", tc.name, body)
		}
		if tc.name == "trigger" {
			if body.Data.Status != tc.wantStatus || body.Data.LogID == 0 || len(body.Data.LogIDs) == 0 {
				t.Fatalf("unexpected legacy trigger data: %+v", body.Data)
			}
			continue
		}
		if body.Data.Status != tc.wantStatus {
			t.Fatalf("unexpected legacy %s status: %+v", tc.name, body.Data)
		}
	}
	if runCalled.Load() != 1 {
		t.Fatalf("legacy trigger should call executor once, got %d", runCalled.Load())
	}
}

func TestLegacyWriteSuccessEnvelopes(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/auth/doLogin")

	req, _ := http.NewRequest(http.MethodPost, "/jobgroup/save", strings.NewReader("appName=legacy-envelope-group&title=Legacy+Envelope+Group&addressType=0"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy jobgroup save success: want 200 got %d", resp.StatusCode)
	}
	var groupSaveBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			ID      int64  `json:"id"`
			AppName string `json:"appName"`
			Title   string `json:"title"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&groupSaveBody); err != nil {
		t.Fatal(err)
	}
	if groupSaveBody.Code != 200 || !groupSaveBody.Data.Success || groupSaveBody.Data.ID == 0 || groupSaveBody.Data.AppName != "legacy-envelope-group" || groupSaveBody.Data.Title != "Legacy Envelope Group" || groupSaveBody.Data.Summary != "执行器已创建" || groupSaveBody.Content != "执行器已创建" || groupSaveBody.Msg != "执行器已创建" {
		t.Fatalf("unexpected legacy jobgroup save envelope: %+v", groupSaveBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/jobgroup/update", strings.NewReader(fmt.Sprintf("id=%d&appName=legacy-envelope-group&title=Legacy+Envelope+Group+Updated&addressType=0", groupSaveBody.Data.ID)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy jobgroup update success: want 200 got %d", resp.StatusCode)
	}
	var groupUpdateBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			ID      int64  `json:"id"`
			AppName string `json:"appName"`
			Title   string `json:"title"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&groupUpdateBody); err != nil {
		t.Fatal(err)
	}
	if groupUpdateBody.Code != 200 || !groupUpdateBody.Data.Success || groupUpdateBody.Data.ID != groupSaveBody.Data.ID || groupUpdateBody.Data.AppName != "legacy-envelope-group" || groupUpdateBody.Data.Title != "Legacy Envelope Group Updated" || groupUpdateBody.Data.Summary != "执行器已更新" || groupUpdateBody.Content != "执行器已更新" || groupUpdateBody.Msg != "执行器已更新" {
		t.Fatalf("unexpected legacy jobgroup update envelope: %+v", groupUpdateBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/jobinfo/add", strings.NewReader(fmt.Sprintf("jobGroup=%d&jobDesc=legacy+envelope+job&author=tester&scheduleType=CRON&scheduleConf=0%%2F5+*+*+*+*+%%3F&executorRouteStrategy=FIRST&executorHandler=legacyEnvelopeHandler", groupSaveBody.Data.ID)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy jobinfo add for remove success: want 200 got %d", resp.StatusCode)
	}
	var jobAddBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			ID      int64  `json:"id"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&jobAddBody); err != nil {
		t.Fatal(err)
	}
	if jobAddBody.Code != 200 || !jobAddBody.Data.Success || jobAddBody.Data.ID == 0 || jobAddBody.Data.Summary != "任务已创建" || jobAddBody.Content != "任务已创建" || jobAddBody.Msg != "任务已创建" {
		t.Fatalf("unexpected legacy jobinfo add envelope: %+v", jobAddBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/jobinfo/remove", strings.NewReader(fmt.Sprintf("id=%d", jobAddBody.Data.ID)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy jobinfo remove success: want 200 got %d", resp.StatusCode)
	}
	var jobRemoveBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			ID      int64  `json:"id"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&jobRemoveBody); err != nil {
		t.Fatal(err)
	}
	if jobRemoveBody.Code != 200 || !jobRemoveBody.Data.Success || jobRemoveBody.Data.ID != jobAddBody.Data.ID || jobRemoveBody.Data.Summary != "任务已删除" || jobRemoveBody.Content != "任务已删除" || jobRemoveBody.Msg != "任务已删除" {
		t.Fatalf("unexpected legacy jobinfo remove envelope: %+v", jobRemoveBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/user/add", strings.NewReader("username=legacy-envelope-user&password=legacypass123&role=0&permission=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy user add success: want 200 got %d", resp.StatusCode)
	}
	var userAddBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success  bool   `json:"success"`
			ID       int64  `json:"id"`
			Username string `json:"username"`
			Summary  string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&userAddBody); err != nil {
		t.Fatal(err)
	}
	if userAddBody.Code != 200 || !userAddBody.Data.Success || userAddBody.Data.ID == 0 || userAddBody.Data.Username != "legacy-envelope-user" || userAddBody.Data.Summary != "用户已创建" || userAddBody.Content != "用户已创建" || userAddBody.Msg != "用户已创建" {
		t.Fatalf("unexpected legacy user add envelope: %+v", userAddBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/user/update", strings.NewReader(fmt.Sprintf("id=%d&username=legacy-envelope-user&role=1&permission=", userAddBody.Data.ID)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy user update success: want 200 got %d", resp.StatusCode)
	}
	var userUpdateBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success  bool   `json:"success"`
			ID       int64  `json:"id"`
			Username string `json:"username"`
			Summary  string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&userUpdateBody); err != nil {
		t.Fatal(err)
	}
	if userUpdateBody.Code != 200 || !userUpdateBody.Data.Success || userUpdateBody.Data.ID != userAddBody.Data.ID || userUpdateBody.Data.Username != "legacy-envelope-user" || userUpdateBody.Data.Summary != "用户已更新" || userUpdateBody.Content != "用户已更新" || userUpdateBody.Msg != "用户已更新" {
		t.Fatalf("unexpected legacy user update envelope: %+v", userUpdateBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/user/remove", strings.NewReader(fmt.Sprintf("id=%d", userAddBody.Data.ID)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy user remove success: want 200 got %d", resp.StatusCode)
	}
	var userRemoveBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			ID      int64  `json:"id"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&userRemoveBody); err != nil {
		t.Fatal(err)
	}
	if userRemoveBody.Code != 200 || !userRemoveBody.Data.Success || userRemoveBody.Data.ID != userAddBody.Data.ID || userRemoveBody.Data.Summary != "用户已删除" || userRemoveBody.Content != "用户已删除" || userRemoveBody.Msg != "用户已删除" {
		t.Fatalf("unexpected legacy user remove envelope: %+v", userRemoveBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/jobgroup/remove", strings.NewReader(fmt.Sprintf("id=%d", groupSaveBody.Data.ID)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy jobgroup remove success: want 200 got %d", resp.StatusCode)
	}
	var groupRemoveBody struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			ID      int64  `json:"id"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&groupRemoveBody); err != nil {
		t.Fatal(err)
	}
	if groupRemoveBody.Code != 200 || !groupRemoveBody.Data.Success || groupRemoveBody.Data.ID != groupSaveBody.Data.ID || groupRemoveBody.Data.Summary != "执行器已删除" || groupRemoveBody.Content != "执行器已删除" || groupRemoveBody.Msg != "执行器已删除" {
		t.Fatalf("unexpected legacy jobgroup remove envelope: %+v", groupRemoveBody)
	}
}

func TestLegacyReadSuccessEnvelopes(t *testing.T) {
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/log" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"content":"legacy normalized log","fromLineNum":1,"toLineNum":1,"end":true}`))
	}))
	defer executor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/auth/doLogin")
	postJSON(t, app, token, "/api/users", `{"username":"legacy-read-user","password":"readpass123","role":0,"permission":"1"}`)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"legacy-read-group","title":"Legacy Read Group","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"legacy read job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"legacyReadHandler"}`)
	postForm(t, app, token, csrfToken, "/jobinfo/trigger", "id=1")

	req, _ := http.NewRequest(http.MethodGet, "/user/loadById?id=2", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy user load success: want 200 got %d", resp.StatusCode)
	}
	var userBody struct {
		Code int `json:"code"`
		Data struct {
			ID       int64  `json:"id"`
			Username string `json:"username"`
		} `json:"data"`
		Content struct {
			ID       int64  `json:"id"`
			Username string `json:"username"`
		} `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&userBody); err != nil {
		t.Fatal(err)
	}
	if userBody.Code != 200 || userBody.Data.ID != 2 || userBody.Data.Username != "legacy-read-user" || userBody.Content != userBody.Data {
		t.Fatalf("unexpected legacy user load envelope: %+v", userBody)
	}

	logID := latestLogID(t, app, token)
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/joblog/logDetailCat?logId=%d&fromLineNum=0", logID), nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy logDetailCat normalized line success: want 200 got %d", resp.StatusCode)
	}
	var logBody struct {
		Code        int    `json:"code"`
		Content     string `json:"content"`
		FromLineNum int    `json:"fromLineNum"`
		ToLineNum   int    `json:"toLineNum"`
		End         bool   `json:"end"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&logBody); err != nil {
		t.Fatal(err)
	}
	if logBody.Code != 200 || logBody.Content != "legacy normalized log" || logBody.FromLineNum != 1 || logBody.ToLineNum != 1 || !logBody.End {
		t.Fatalf("unexpected legacy logDetailCat normalized envelope: %+v", logBody)
	}
}

func TestAdminDetailAndLegacyPageResponseShapes(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)

	postJSON(t, app, token, "/api/job-groups", `{"appName":"shape-group-a","title":"Shape Group A","addressType":0}`)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"shape-group-b","title":"Shape Group B","addressType":0}`)
	postJSON(t, app, token, "/api/users", `{"username":"shape-user","password":"shapeuser123","role":0,"permission":"1"}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"shape job a","author":"alice","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"shapeHandlerA"}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":2,"jobDesc":"shape job b","author":"bob","scheduleType":"CRON","scheduleConf":"0/10 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"shapeHandlerB"}`)

	req, _ := http.NewRequest(http.MethodGet, "/api/users/2", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("modern user detail success: want 200 got %d", resp.StatusCode)
	}
	var userDetail struct {
		Code int `json:"code"`
		Data struct {
			ID       int64  `json:"id"`
			Username string `json:"username"`
			Role     int    `json:"role"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&userDetail); err != nil {
		t.Fatal(err)
	}
	if userDetail.Code != 200 || userDetail.Data.ID != 2 || userDetail.Data.Username != "shape-user" || userDetail.Data.Role != 0 {
		t.Fatalf("unexpected modern user detail envelope: %+v", userDetail)
	}

	req, _ = http.NewRequest(http.MethodGet, "/api/job-groups/2", nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("modern group detail success: want 200 got %d", resp.StatusCode)
	}
	var groupDetail struct {
		Code int `json:"code"`
		Data struct {
			ID      int64  `json:"id"`
			AppName string `json:"appName"`
			Title   string `json:"title"`
		} `json:"data"`
		Content struct {
			ID      int64  `json:"id"`
			AppName string `json:"appName"`
			Title   string `json:"title"`
		} `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&groupDetail); err != nil {
		t.Fatal(err)
	}
	if groupDetail.Code != 200 || groupDetail.Data.ID != 2 || groupDetail.Data.AppName != "shape-group-b" || groupDetail.Data.Title != "Shape Group B" || groupDetail.Content != groupDetail.Data {
		t.Fatalf("unexpected modern group detail envelope: %+v", groupDetail)
	}

	req, _ = http.NewRequest(http.MethodGet, "/api/jobs/2", nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("modern job detail success: want 200 got %d", resp.StatusCode)
	}
	var jobDetail struct {
		Code int `json:"code"`
		Data struct {
			ID              int64  `json:"id"`
			JobGroup        int64  `json:"jobGroup"`
			JobDesc         string `json:"jobDesc"`
			ExecutorHandler string `json:"executorHandler"`
		} `json:"data"`
		Content struct {
			ID              int64  `json:"id"`
			JobGroup        int64  `json:"jobGroup"`
			JobDesc         string `json:"jobDesc"`
			ExecutorHandler string `json:"executorHandler"`
		} `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&jobDetail); err != nil {
		t.Fatal(err)
	}
	if jobDetail.Code != 200 || jobDetail.Data.ID != 2 || jobDetail.Data.JobGroup != 2 || jobDetail.Data.JobDesc != "shape job b" || jobDetail.Data.ExecutorHandler != "shapeHandlerB" || jobDetail.Content != jobDetail.Data {
		t.Fatalf("unexpected modern job detail envelope: %+v", jobDetail)
	}

	req, _ = http.NewRequest(http.MethodGet, "/jobgroup/pageList?start=0&length=1", nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy jobgroup pageList shape: want 200 got %d", resp.StatusCode)
	}
	var groupPage struct {
		RecordsTotal    int `json:"recordsTotal"`
		RecordsFiltered int `json:"recordsFiltered"`
		Data            []struct {
			ID      int64  `json:"id"`
			AppName string `json:"appName"`
			Title   string `json:"title"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&groupPage); err != nil {
		t.Fatal(err)
	}
	if groupPage.RecordsTotal != 2 || groupPage.RecordsFiltered != 2 || len(groupPage.Data) != 1 || groupPage.Data[0].AppName != "shape-group-a" || groupPage.Data[0].Title != "Shape Group A" {
		t.Fatalf("unexpected legacy jobgroup pageList envelope: %+v", groupPage)
	}

	req, _ = http.NewRequest(http.MethodGet, "/jobinfo/pageList?start=1&length=1", nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy jobinfo pageList shape: want 200 got %d", resp.StatusCode)
	}
	var jobPage struct {
		RecordsTotal    int `json:"recordsTotal"`
		RecordsFiltered int `json:"recordsFiltered"`
		Data            []struct {
			ID              int64  `json:"id"`
			JobGroup        int64  `json:"jobGroup"`
			JobDesc         string `json:"jobDesc"`
			ExecutorHandler string `json:"executorHandler"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&jobPage); err != nil {
		t.Fatal(err)
	}
	if jobPage.RecordsTotal != 2 || jobPage.RecordsFiltered != 2 || len(jobPage.Data) != 1 || jobPage.Data[0].JobDesc != "shape job b" || jobPage.Data[0].ExecutorHandler != "shapeHandlerB" {
		t.Fatalf("unexpected legacy jobinfo pageList envelope: %+v", jobPage)
	}

	req, _ = http.NewRequest(http.MethodGet, "/user/pageList?username=shape&start=0&length=10", nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy user pageList shape: want 200 got %d", resp.StatusCode)
	}
	var userPage struct {
		RecordsTotal    int `json:"recordsTotal"`
		RecordsFiltered int `json:"recordsFiltered"`
		Data            []struct {
			ID       int64  `json:"id"`
			Username string `json:"username"`
			Role     int    `json:"role"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&userPage); err != nil {
		t.Fatal(err)
	}
	if userPage.RecordsTotal != 1 || userPage.RecordsFiltered != 1 || len(userPage.Data) != 1 || userPage.Data[0].Username != "shape-user" || userPage.Data[0].Role != 0 {
		t.Fatalf("unexpected legacy user pageList envelope: %+v", userPage)
	}
}

func TestLogDetailAndGlueHistorySuccessEnvelopes(t *testing.T) {
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/run":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"msg":"run ok"}`))
		case "/log":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"content":"history line 1","fromLineNum":1,"toLineNum":1,"end":true}`))
		default:
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
	}))
	defer executor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"history-group","title":"History Group","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"history job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"historyHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/glue", `{"glueType":"GLUE_SHELL","glueSource":"echo history v1","glueRemark":"history v1"}`)
	postJSON(t, app, token, "/api/jobs/1/glue", `{"glueType":"GLUE_SHELL","glueSource":"echo history v2","glueRemark":"history v2"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)

	req, _ := http.NewRequest(http.MethodGet, "/api/jobs/1/glue/history", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("glue history success: want 200 got %d", resp.StatusCode)
	}
	var glueHistory struct {
		Code int `json:"code"`
		Data []struct {
			GlueType   string `json:"glueType"`
			GlueSource string `json:"glueSource"`
			GlueRemark string `json:"glueRemark"`
		} `json:"data"`
		Content []struct {
			GlueType   string `json:"glueType"`
			GlueSource string `json:"glueSource"`
			GlueRemark string `json:"glueRemark"`
		} `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&glueHistory); err != nil {
		t.Fatal(err)
	}
	if glueHistory.Code != 200 || len(glueHistory.Data) != 2 || len(glueHistory.Content) != 2 {
		t.Fatalf("unexpected glue history envelope: %+v", glueHistory)
	}
	if glueHistory.Data[0].GlueSource != "echo history v2" || glueHistory.Data[0].GlueRemark != "history v2" || glueHistory.Data[1].GlueSource != "echo history v1" || glueHistory.Content[0] != glueHistory.Data[0] || glueHistory.Content[1] != glueHistory.Data[1] {
		t.Fatalf("unexpected glue history data/content symmetry: %+v", glueHistory)
	}

	logID := latestLogID(t, app, token)
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/logs/%d", logID), nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("log detail success: want 200 got %d", resp.StatusCode)
	}
	var logDetail struct {
		Code int `json:"code"`
		Data struct {
			ID              int64  `json:"id"`
			JobGroup        int64  `json:"jobGroup"`
			JobID           int64  `json:"jobId"`
			ExecutorHandler string `json:"executorHandler"`
		} `json:"data"`
		Content struct {
			ID              int64  `json:"id"`
			JobGroup        int64  `json:"jobGroup"`
			JobID           int64  `json:"jobId"`
			ExecutorHandler string `json:"executorHandler"`
		} `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&logDetail); err != nil {
		t.Fatal(err)
	}
	if logDetail.Code != 200 || logDetail.Data.ID != logID || logDetail.Data.JobGroup != 1 || logDetail.Data.JobID != 1 || logDetail.Data.ExecutorHandler != "historyHandler" || logDetail.Content != logDetail.Data {
		t.Fatalf("unexpected log detail envelope: %+v", logDetail)
	}
}

func TestPasswordChangeUpdatesLoginCredentials(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, csrfToken := loginTokenAndCSRFWithPath(t, app, "/api/auth/login")

	req, _ := http.NewRequest(http.MethodPost, "/api/profile/password", strings.NewReader(`{"password":"newpassword123"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("change password success: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success  bool   `json:"success"`
			Username string `json:"username"`
			Summary  string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 200 || !body.Data.Success || body.Data.Username != "admin" || body.Data.Summary != "密码已更新" || body.Content != "密码已更新" || body.Msg != "密码已更新" {
		t.Fatalf("unexpected password change success response: %+v", body)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"admin","password":"admin123456"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old password login after change: want 401 got %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"admin","password":"newpassword123"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("new password login after change: want 200 got %d", resp.StatusCode)
	}
	var loginBody struct {
		Code int `json:"code"`
		Data struct {
			Token string `json:"token"`
			User  struct {
				Username string `json:"username"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&loginBody); err != nil {
		t.Fatal(err)
	}
	if loginBody.Code != 200 || loginBody.Data.Token == "" || loginBody.Data.User.Username != "admin" {
		t.Fatalf("unexpected login body after password change: %+v", loginBody)
	}
}

func TestLegacyLogKillPropagatesExecutorErrors(t *testing.T) {
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/run":
			_, _ = w.Write([]byte(`{"code":200,"msg":"legacy run ok"}`))
		case "/kill":
			_, _ = w.Write([]byte(`{"code":500,"msg":"legacy kill failed"}`))
		default:
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
	}))
	defer executor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, _ := loginTokenAndCSRFWithPath(t, app, "/auth/doLogin")
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"legacy-kill-fail","title":"Legacy Kill Fail","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"legacy kill fail job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"legacyKillFailHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	before := listLogs(t, app, token)
	if len(before) == 0 {
		t.Fatal("expected log row before failed legacy kill")
	}

	assertLegacyError(t, app, token, http.MethodPost, fmt.Sprintf("/joblog/logKill?id=%d", latestLogID(t, app, token)), "", http.StatusBadRequest, 500, "legacy kill failed")

	logs := listLogs(t, app, token)
	if len(logs) == 0 {
		t.Fatal("expected log row after failed legacy kill")
	}
	if logs[0].HandleCode != before[0].HandleCode || logs[0].HandleMsg != before[0].HandleMsg {
		t.Fatalf("failed legacy kill should preserve log state: before=%+v after=%+v", before[0], logs[0])
	}
}

func TestLegacyLogKillReturnsBadGatewayOnExecutorTransportErrors(t *testing.T) {
	executor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/run" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"msg":"run ok"}`))
			return
		}
		if r.URL.Path != "/kill" {
			t.Fatalf("unexpected executor path: %s", r.URL.Path)
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Fatal("response writer does not support hijacking")
		}
		conn, _, err := hj.Hijack()
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.Close()
	}))
	defer executor.Close()

	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, _ := loginTokenAndCSRFWithPath(t, app, "/auth/doLogin")
	postJSON(t, app, token, "/api/job-groups", fmt.Sprintf(`{"appName":"transport-kill","title":"Transport Kill","addressType":1,"addressList":%q}`, executor.URL))
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"transport kill job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorRouteStrategy":"FIRST","executorHandler":"transportKillHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)

	reqPath := fmt.Sprintf("/joblog/logKill?id=%d", latestLogID(t, app, token))
	req, _ := http.NewRequest(http.MethodPost, reqPath, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if csrfValue, ok := csrfByToken.Load(token); ok {
		req.Header.Set("X-CSRF-Token", csrfValue.(string))
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("legacy kill transport error: want 502 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 502 || body.Msg == "" {
		t.Fatalf("unexpected transport error response: %+v", body)
	}
}

func TestAuthenticatedWritesRequireCSRFToken(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)

	req, _ := http.NewRequest(http.MethodPost, "/api/job-groups", strings.NewReader(`{"appName":"demo-executor","title":"Demo Executor","addressType":0}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("write without csrf: want 403 got %d", resp.StatusCode)
	}
	var csrfBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&csrfBody); err != nil {
		t.Fatal(err)
	}
	if csrfBody.Code != 403 || csrfBody.Msg != "CSRF 校验失败" {
		t.Fatalf("unexpected csrf rejection response: %+v", csrfBody)
	}

	postJSON(t, app, token, "/api/job-groups", `{"appName":"demo-executor","title":"Demo Executor","addressType":0}`)
}

func TestAuthenticatedWritesRejectTokenWithoutCSRFClaim(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, auth.Claims{
		Username: "admin",
		Role:     1,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}).SignedString([]byte("test-secret"))
	if err != nil {
		t.Fatal(err)
	}

	req, _ := http.NewRequest(http.MethodPost, "/api/job-groups", strings.NewReader(`{"appName":"demo-executor","title":"Demo Executor","addressType":0}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("legacy token without csrf claim: want 403 got %d", resp.StatusCode)
	}
	var missingClaimBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&missingClaimBody); err != nil {
		t.Fatal(err)
	}
	if missingClaimBody.Code != 403 || missingClaimBody.Msg != "CSRF 校验失败" {
		t.Fatalf("unexpected missing csrf claim response: %+v", missingClaimBody)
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
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 401 || body.Msg != "执行器鉴权失败" {
		t.Fatalf("unexpected registry unauthorized response: %+v", body)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/executor/registry", strings.NewReader(`{`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Executor-Token", "test-token")
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("registry invalid payload: want 400 got %d", resp.StatusCode)
	}
	var invalidPayloadBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&invalidPayloadBody); err != nil {
		t.Fatal(err)
	}
	if invalidPayloadBody.Code != 400 || invalidPayloadBody.Msg != "请求格式错误" {
		t.Fatalf("unexpected registry invalid payload response: %+v", invalidPayloadBody)
	}
}

func TestExecutorCallbackUpdatesLogHandle(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"callback-executor","title":"Callback Executor","addressType":0}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"callback job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"callbackHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	logID := latestLogID(t, app, token)

	req, _ := http.NewRequest(http.MethodPost, "/api/executor/callback", strings.NewReader(fmt.Sprintf(`[{"logId":%d,"logDateTim":1710000000000,"handleCode":200,"handleMsg":"callback success"}]`, logID)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("callback without executor token: want 401 got %d", resp.StatusCode)
	}
	var unauthorizedBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&unauthorizedBody); err != nil {
		t.Fatal(err)
	}
	if unauthorizedBody.Code != 401 || unauthorizedBody.Msg != "执行器鉴权失败" {
		t.Fatalf("unexpected callback unauthorized response: %+v", unauthorizedBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/executor/callback", strings.NewReader(fmt.Sprintf(`[{"logId":%d,"logDateTim":1710000000000,"handleCode":200,"handleMsg":"callback success"}]`, logID)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("XXL-JOB-ACCESS-TOKEN", "test-token")
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("callback: want 200 got %d", resp.StatusCode)
	}
	var callbackResp struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			Summary string `json:"summary"`
			Count   int    `json:"count"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&callbackResp); err != nil {
		t.Fatal(err)
	}
	if callbackResp.Code != 200 || !callbackResp.Data.Success || callbackResp.Data.Summary != "Success" || callbackResp.Data.Count != 1 || callbackResp.Content != "Success" || callbackResp.Msg != "Success" {
		t.Fatalf("unexpected callback response: %+v", callbackResp)
	}
	logs := listLogs(t, app, token)
	logRow := logByJobID(t, logs, 1)
	if logRow.HandleCode != 200 || logRow.HandleMsg != "callback success" {
		t.Fatalf("callback did not update log handle: %+v", logRow)
	}
}

func TestExecutorCallbackRejectsEmptyBatchAndInvalidLogID(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}

	req, _ := http.NewRequest(http.MethodPost, "/api/executor/callback", strings.NewReader(`{`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("XXL-JOB-ACCESS-TOKEN", "test-token")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid callback payload: want 400 got %d", resp.StatusCode)
	}
	var invalidPayloadBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&invalidPayloadBody); err != nil {
		t.Fatal(err)
	}
	if invalidPayloadBody.Code != 400 || invalidPayloadBody.Msg != "请求格式错误" {
		t.Fatalf("unexpected invalid callback payload response: %+v", invalidPayloadBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/executor/callback", strings.NewReader(`[]`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("XXL-JOB-ACCESS-TOKEN", "test-token")
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty callback batch: want 400 got %d", resp.StatusCode)
	}
	var emptyBatchBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&emptyBatchBody); err != nil {
		t.Fatal(err)
	}
	if emptyBatchBody.Code != 400 || emptyBatchBody.Msg != "回调列表不能为空" {
		t.Fatalf("unexpected empty callback response: %+v", emptyBatchBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/executor/callback", strings.NewReader(`[{"logId":0,"logDateTim":1710000000000,"handleCode":500,"handleMsg":"invalid"}]`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("XXL-JOB-ACCESS-TOKEN", "test-token")
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("callback invalid log id: want 400 got %d", resp.StatusCode)
	}
	var invalidLogBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&invalidLogBody); err != nil {
		t.Fatal(err)
	}
	if invalidLogBody.Code != 400 || invalidLogBody.Msg != "logId 必须大于 0" {
		t.Fatalf("unexpected callback invalid log response: %+v", invalidLogBody)
	}
}

func TestExecutorCallbackMissingLogReturnsNotFound(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}

	req, _ := http.NewRequest(http.MethodPost, "/api/executor/callback", strings.NewReader(`[{"logId":999,"logDateTim":1710000000000,"handleCode":200,"handleMsg":"missing log"}]`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("XXL-JOB-ACCESS-TOKEN", "test-token")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("callback missing log: want 404 got %d", resp.StatusCode)
	}
	var body struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 404 || body.Msg != "资源不存在" {
		t.Fatalf("unexpected callback missing log response: %+v", body)
	}
}

func TestExecutorBeatRequiresTokenAndReturnsSuccess(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}

	req, _ := http.NewRequest(http.MethodPost, "/api/executor/beat", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("beat without executor token: want 401 got %d", resp.StatusCode)
	}
	var unauthorizedBeatBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&unauthorizedBeatBody); err != nil {
		t.Fatal(err)
	}
	if unauthorizedBeatBody.Code != 401 || unauthorizedBeatBody.Msg != "执行器鉴权失败" {
		t.Fatalf("unexpected beat unauthorized response: %+v", unauthorizedBeatBody)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/executor/beat", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Executor-Token", "test-token")
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("beat: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 200 || !body.Data.Success || body.Data.Summary != "Success" || body.Content != "Success" || body.Msg != "Success" {
		t.Fatalf("unexpected beat response: %+v", body)
	}
}

func TestRollingLogStreamReturnsSSEChunks(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"stream-executor","title":"Stream Executor","addressType":0}`)
	postJSON(t, app, token, "/api/jobs", `{"jobGroup":1,"jobDesc":"stream job","author":"tester","scheduleType":"CRON","scheduleConf":"0/5 * * * * ?","executorHandler":"streamHandler"}`)
	postJSON(t, app, token, "/api/jobs/1/trigger", `{}`)
	logID := latestLogID(t, app, token)

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("/api/logs/%d/stream?fromLineNum=1", logID), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("stream log without auth: want 401 got %d", resp.StatusCode)
	}
	var unauthorizedBody struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&unauthorizedBody); err != nil {
		t.Fatal(err)
	}
	if unauthorizedBody.Code != 401 || unauthorizedBody.Msg != "未登录或会话已过期" {
		t.Fatalf("unexpected stream log unauthorized response: %+v", unauthorizedBody)
	}

	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/logs/%d/stream?fromLineNum=1", logID), nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req, 3000)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "event: chunk") || !strings.Contains(text, "\"fromLineNum\":1") || !strings.Contains(text, "event: end") {
		t.Fatalf("unexpected sse stream body: %s", text)
	}
}

func TestExecutorRegistryUpdatesGroupOnlineAddress(t *testing.T) {
	app, err := admin.NewApp(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, app)
	postJSON(t, app, token, "/api/job-groups", `{"appName":"sample","title":"Sample Executor","addressType":0}`)

	req, _ := http.NewRequest(http.MethodPost, "/api/executor/registry", strings.NewReader(`{"registryKey":"sample","registryValue":"http://127.0.0.1:9999"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Executor-Token", "test-token")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("registry: want 200 got %d", resp.StatusCode)
	}
	var registryResp struct {
		Code    int    `json:"code"`
		Content string `json:"content"`
		Msg     string `json:"msg"`
		Data    struct {
			Success bool   `json:"success"`
			Summary string `json:"summary"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&registryResp); err != nil {
		t.Fatal(err)
	}
	if registryResp.Code != 200 || !registryResp.Data.Success || registryResp.Data.Summary != "Success" || registryResp.Content != "Success" || registryResp.Msg != "Success" {
		t.Fatalf("unexpected registry response: %+v", registryResp)
	}

	req, _ = http.NewRequest(http.MethodGet, "/api/job-groups", nil)
	setAuthHeaders(req, token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data []struct {
			RegistryList string `json:"registryList"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data) != 1 || body.Data[0].RegistryList != "http://127.0.0.1:9999" {
		t.Fatalf("unexpected registry list: %+v", body.Data)
	}
}

func testConfig() config.Config {
	cfg := config.Load()
	cfg.Database.Driver = "sqlite3"
	cfg.Database.DSN = fmt.Sprintf("file:test-go-job-%d?mode=memory&cache=shared", atomic.AddInt64(&testDBSeq, 1))
	cfg.Security.JWTSecret = "test-secret"
	cfg.Executor.Token = "test-token"
	cfg.Scheduler.Enabled = false
	return cfg
}

func loginToken(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}) string {
	t.Helper()
	return loginTokenWith(t, app, "admin", "admin123")
}

func loginTokenWith(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, username string, password string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(fmt.Sprintf(`{"username":%q,"password":%q}`, username, password)))
	req.Header.Set("Content-Type", "application/json")
	token, _ := loginWithRequest(t, app, req)
	return token
}

func loginTokenAndCSRFWithPath(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, path string) (string, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, path, strings.NewReader("userName=admin&password=admin123"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return loginWithRequest(t, app, req)
}

func loginWithRequest(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, req *http.Request) (string, string) {
	t.Helper()
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data struct {
			Token     string `json:"token"`
			CSRFToken string `json:"csrfToken"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Token == "" {
		t.Fatal("empty token")
	}
	if body.Data.CSRFToken == "" {
		t.Fatal("empty csrf token")
	}
	csrfByToken.Store(body.Data.Token, body.Data.CSRFToken)
	return body.Data.Token, body.Data.CSRFToken
}

func assertListCount(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string, path string, want int) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, path, nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data []map[string]interface{} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data) != want {
		t.Fatalf("%s: want %d row(s), got %d", path, want, len(body.Data))
	}
}

func assertGroupFieldValues(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string, path string, field string, want []string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, path, nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: want 200 got %d", path, resp.StatusCode)
	}
	var body struct {
		Data []map[string]interface{} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data) != len(want) {
		t.Fatalf("%s: want %d row(s), got %d", path, len(want), len(body.Data))
	}
	got := make([]string, 0, len(body.Data))
	for _, row := range body.Data {
		value, _ := row[field].(string)
		got = append(got, value)
	}
	slices.Sort(got)
	want = append([]string(nil), want...)
	slices.Sort(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: want %s=%v, got %v", path, field, want, got)
	}
}

func assertLegacyPage(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string, path string, wantTotal int, wantData int) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, path, nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: want 200 got %d", path, resp.StatusCode)
	}
	var body struct {
		RecordsTotal    int                      `json:"recordsTotal"`
		RecordsFiltered int                      `json:"recordsFiltered"`
		Data            []map[string]interface{} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.RecordsTotal != wantTotal || body.RecordsFiltered != wantTotal || len(body.Data) != wantData {
		t.Fatalf("%s: want total=%d data=%d, got total=%d filtered=%d data=%d", path, wantTotal, wantData, body.RecordsTotal, body.RecordsFiltered, len(body.Data))
	}
}

func assertNextTriggerTimes(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string, path string, want int) []string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, path, nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: want 200 got %d", path, resp.StatusCode)
	}
	var body struct {
		Data    []string `json:"data"`
		Content []string `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data) != want {
		t.Fatalf("%s: want %d next trigger times, got %d (%+v)", path, want, len(body.Data), body.Data)
	}
	if len(body.Content) != len(body.Data) {
		t.Fatalf("%s: content/data length mismatch: %+v / %+v", path, body.Content, body.Data)
	}
	for i, value := range body.Data {
		if body.Content[i] != value {
			t.Fatalf("%s: content/data mismatch at %d: %q != %q", path, i, body.Content[i], value)
		}
		if _, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.Local); err != nil {
			t.Fatalf("%s: invalid time %q: %v", path, value, err)
		}
	}
	return body.Data
}

func assertLegacyLoadGroup(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string, path string, wantAppName string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, path, nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: want 200 got %d", path, resp.StatusCode)
	}
	var body struct {
		Data struct {
			AppName string `json:"appName"`
		} `json:"data"`
		Content struct {
			AppName string `json:"appName"`
		} `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Data.AppName != wantAppName || body.Content.AppName != wantAppName {
		t.Fatalf("%s: want appName %q in data/content, got %+v", path, wantAppName, body)
	}
}

func assertFixedRateNextTriggerTimes(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string, path string) {
	t.Helper()
	values := assertNextTriggerTimes(t, app, token, path, 5)
	for i := 1; i < len(values); i++ {
		prev, _ := time.ParseInLocation("2006-01-02 15:04:05", values[i-1], time.Local)
		next, _ := time.ParseInLocation("2006-01-02 15:04:05", values[i], time.Local)
		if got := next.Sub(prev); got != 10*time.Second {
			t.Fatalf("%s: want 10s interval at %d, got %s from %+v", path, i, got, values)
		}
	}
}

func postJSON(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string, path string, body string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: want 200 got %d", path, resp.StatusCode)
	}
}

func postForm(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string, csrfToken string, path string, body string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: want 200 got %d", path, resp.StatusCode)
	}
}

func assertLegacyWriteOK(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string, csrfToken string, path string, body string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-CSRF-Token", csrfToken)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: want 200 got %d", path, resp.StatusCode)
	}
	var got struct {
		Code    int         `json:"code"`
		Data    interface{} `json:"data"`
		Content string      `json:"content"`
		Msg     string      `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Code != 200 {
		t.Fatalf("%s: unexpected legacy write response: %+v", path, got)
	}
	switch data := got.Data.(type) {
	case bool:
		if !data {
			t.Fatalf("%s: unexpected legacy bool write response: %+v", path, got)
		}
	case map[string]interface{}:
		success, _ := data["success"].(bool)
		if !success {
			t.Fatalf("%s: unexpected legacy envelope write response: %+v", path, got)
		}
	default:
		t.Fatalf("%s: unexpected legacy write data type: %T %+v", path, got.Data, got)
	}
}

func assertLegacyError(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string, method string, path string, body string, wantStatus int, wantCode int, wantMsg string) {
	t.Helper()
	req, _ := http.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != wantStatus {
		t.Fatalf("%s: want %d got %d", path, wantStatus, resp.StatusCode)
	}
	var got struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Code != wantCode || got.Msg != wantMsg {
		t.Fatalf("%s: unexpected legacy error response: %+v", path, got)
	}
}

func csrfByTokenValue(t *testing.T, token string) string {
	t.Helper()
	value, ok := csrfByToken.Load(token)
	if !ok {
		t.Fatalf("missing csrf token for %s", token)
	}
	csrfToken, _ := value.(string)
	if csrfToken == "" {
		t.Fatalf("empty csrf token for %s", token)
	}
	return csrfToken
}

func latestLogID(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string) int64 {
	t.Helper()
	logs := listLogs(t, app, token)
	if len(logs) == 0 {
		t.Fatal("empty logs")
	}
	return logs[0].ID
}

type testLogRow struct {
	ID              int64  `json:"id"`
	JobID           int64  `json:"jobId"`
	ExecutorAddress string `json:"executorAddress"`
	HandleCode      int    `json:"handleCode"`
	HandleMsg       string `json:"handleMsg"`
}

func listLogs(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string) []testLogRow {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, "/api/logs", nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data []testLogRow `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body.Data
}

func assertGlueLatest(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, token string, jobID int64, wantType string, wantSource string, wantRemark string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("/api/jobs/%d/glue", jobID), nil)
	setAuthHeaders(req, token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get glue: want 200 got %d", resp.StatusCode)
	}
	var body struct {
		Data struct {
			GlueType   string `json:"glueType"`
			GlueSource string `json:"glueSource"`
			GlueRemark string `json:"glueRemark"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Data.GlueType != wantType || body.Data.GlueSource != wantSource || body.Data.GlueRemark != wantRemark {
		t.Fatalf("unexpected latest glue: %+v", body.Data)
	}
}

func logByJobID(t *testing.T, logs []testLogRow, jobID int64) testLogRow {
	t.Helper()
	for _, row := range logs {
		if row.JobID == jobID {
			return row
		}
	}
	t.Fatalf("missing log for job %d: %+v", jobID, logs)
	return testLogRow{}
}

func logAddressExists(logs []testLogRow, address string) bool {
	for _, row := range logs {
		if row.ExecutorAddress == address {
			return true
		}
	}
	return false
}

func setAuthHeaders(req *http.Request, token string) {
	req.Header.Set("Authorization", "Bearer "+token)
	if isUnsafeTestMethod(req.Method) {
		if csrfToken, ok := csrfByToken.Load(token); ok {
			req.Header.Set("X-CSRF-Token", csrfToken.(string))
		}
	}
}

func isUnsafeTestMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}
