package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/qingfang/go-job/backend/pkg/protocol"
)

func TestSampleExecutorIdleBeatReflectsRunningJob(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	done := make(chan executorReturn, 1)
	go func() {
		done <- postExecutor(t, server, "/run", `{"jobId":1,"executorBlockStrategy":"SERIAL_EXECUTION","executorParams":"sleepMillis=120"}`)
	}()
	waitForBusy(t, server, 1)

	ret := postExecutor(t, server, "/idleBeat", `{"jobId":1}`)
	if ret.Code != 500 || !strings.Contains(ret.Msg, "running") {
		t.Fatalf("unexpected busy idleBeat response: %+v", ret)
	}
	if ret := <-done; ret.Code != 200 {
		t.Fatalf("unexpected run response: %+v", ret)
	}
}

func TestSampleExecutorIdleBeatTargetsSpecificLogID(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	done := make(chan executorReturn, 1)
	go func() {
		done <- postExecutor(t, server, "/run", `{"jobId":15,"logId":1515,"executorBlockStrategy":"SERIAL_EXECUTION","executorParams":"sleepMillis=120"}`)
	}()
	waitForBusy(t, server, 15)

	ret := postExecutor(t, server, "/idleBeat", `{"jobId":15,"logId":1515}`)
	if ret.Code != 500 || !strings.Contains(ret.Msg, "running") {
		t.Fatalf("unexpected busy idleBeat response: %+v", ret)
	}

	idle := postExecutor(t, server, "/idleBeat", `{"jobId":15,"logId":9999}`)
	if idle.Code != 500 || !strings.Contains(idle.Msg, "running") {
		t.Fatalf("unexpected fallback idleBeat response: %+v", idle)
	}

	if ret := <-done; ret.Code != 200 {
		t.Fatalf("unexpected run response: %+v", ret)
	}
}

func TestSampleExecutorIdleBeatSuccessEnvelope(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})

	ret := postExecutor(t, server, "/idleBeat", `{"jobId":999}`)
	if ret.Code != 200 || ret.Msg != "success" {
		t.Fatalf("unexpected idleBeat success response: %+v", ret)
	}
}

func TestSampleExecutorBeatReturnsSuccess(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	ret := postExecutor(t, server, "/beat", `{}`)
	if ret.Code != 200 || ret.Msg != "success" {
		t.Fatalf("unexpected beat response: %+v", ret)
	}
}

func TestSampleExecutorDiscardLaterRejectsConcurrentRun(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	done := make(chan executorReturn, 1)
	go func() {
		done <- postExecutor(t, server, "/run", `{"jobId":2,"executorBlockStrategy":"DISCARD_LATER","executorParams":"sleepMillis=120"}`)
	}()
	waitForBusy(t, server, 2)

	ret := postExecutor(t, server, "/run", `{"jobId":2,"executorBlockStrategy":"DISCARD_LATER"}`)
	if ret.Code != 500 || !strings.Contains(ret.Msg, "DISCARD_LATER") {
		t.Fatalf("unexpected discard response: %+v", ret)
	}
	if ret := <-done; ret.Code != 200 {
		t.Fatalf("unexpected first run response: %+v", ret)
	}
}

func TestSampleExecutorCoverEarlyCancelsPreviousRun(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	firstDone := make(chan executorReturn, 1)
	go func() {
		firstDone <- postExecutor(t, server, "/run", `{"jobId":3,"executorBlockStrategy":"SERIAL_EXECUTION","executorParams":"sleepMillis=500"}`)
	}()
	waitForBusy(t, server, 3)

	second := postExecutor(t, server, "/run", `{"jobId":3,"executorBlockStrategy":"COVER_EARLY"}`)
	if second.Code != 200 {
		t.Fatalf("unexpected cover response: %+v", second)
	}
	first := <-firstDone
	if first.Code != 500 || !strings.Contains(first.Msg, "killed") {
		t.Fatalf("unexpected canceled first response: %+v", first)
	}
}

func TestSampleExecutorKillCancelsRunningJob(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	done := make(chan executorReturn, 1)
	go func() {
		done <- postExecutor(t, server, "/run", `{"jobId":4,"executorBlockStrategy":"SERIAL_EXECUTION","executorParams":"sleepMillis=500"}`)
	}()
	waitForBusy(t, server, 4)

	kill := postExecutor(t, server, "/kill", `{"jobId":4}`)
	if kill.Code != 200 {
		t.Fatalf("unexpected kill response: %+v", kill)
	}
	run := <-done
	if run.Code != 500 || !strings.Contains(run.Msg, "killed") {
		t.Fatalf("unexpected killed run response: %+v", run)
	}
	idle := postExecutor(t, server, "/idleBeat", `{"jobId":4}`)
	if idle.Code != 200 {
		t.Fatalf("job should be idle after kill: %+v", idle)
	}
}

func TestSampleExecutorKillIdleJobFails(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	ret := postExecutor(t, server, "/kill", `{"jobId":5}`)
	if ret.Code != 500 || !strings.Contains(ret.Msg, "not running") {
		t.Fatalf("unexpected idle kill response: %+v", ret)
	}
}

func TestSampleExecutorKillTargetsSpecificLogID(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	done := make(chan executorReturn, 1)
	go func() {
		done <- postExecutor(t, server, "/run", `{"jobId":14,"logId":1414,"executorBlockStrategy":"SERIAL_EXECUTION","executorParams":"sleepMillis=500"}`)
	}()
	waitForBusy(t, server, 14)

	kill := postExecutor(t, server, "/kill", `{"jobId":14,"logId":1414}`)
	if kill.Code != 200 {
		t.Fatalf("unexpected kill response: %+v", kill)
	}
	run := <-done
	if run.Code != 500 || !strings.Contains(run.Msg, "killed") {
		t.Fatalf("unexpected killed run response: %+v", run)
	}
}

func TestSampleExecutorRunSuccessEnvelope(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})

	run := postExecutor(t, server, "/run", `{"jobId":12,"logId":1212,"executorBlockStrategy":"SERIAL_EXECUTION"}`)
	if run.Code != 200 || run.Msg != "sample handler executed" {
		t.Fatalf("unexpected run response: %+v", run)
	}

	logResult := postExecutorLog(t, server, `{"logId":1212,"fromLineNum":1}`)
	if logResult.Code != 200 || logResult.FromLineNum != 1 || logResult.ToLineNum != 2 || !logResult.End {
		t.Fatalf("unexpected run log envelope: %+v", logResult)
	}
	if logResult.Content != "sample handler start\nsample handler executed" {
		t.Fatalf("unexpected run log content: %q", logResult.Content)
	}
}

func TestSampleExecutorLogRespectsFromLineNum(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	run := postExecutor(t, server, "/run", `{"jobId":6,"logId":66,"executorBlockStrategy":"SERIAL_EXECUTION"}`)
	if run.Code != 200 {
		t.Fatalf("unexpected run response: %+v", run)
	}
	logResult := postExecutorLog(t, server, `{"logDateTim":1710000000000,"logId":66,"fromLineNum":2}`)
	if logResult.Code != 200 || logResult.FromLineNum != 2 || logResult.ToLineNum != 2 || !logResult.End {
		t.Fatalf("unexpected log range: %+v", logResult)
	}
	if logResult.Content != "sample handler executed" {
		t.Fatalf("unexpected log content: %q", logResult.Content)
	}
	empty := postExecutorLog(t, server, `{"logId":66,"fromLineNum":3}`)
	if empty.Code != 200 || empty.Content != "" || empty.FromLineNum != 3 || empty.ToLineNum != 2 || !empty.End {
		t.Fatalf("unexpected empty tail log: %+v", empty)
	}
}

func TestSampleExecutorLogAcceptsLogDateTimeField(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	run := postExecutor(t, server, "/run", `{"jobId":16,"logId":166,"executorBlockStrategy":"SERIAL_EXECUTION"}`)
	if run.Code != 200 {
		t.Fatalf("unexpected run response: %+v", run)
	}
	logResult := postExecutorLog(t, server, `{"logDateTime":1710000000000,"logId":166,"fromLineNum":2}`)
	if logResult.Code != 200 || logResult.Content != "sample handler executed" || logResult.FromLineNum != 2 || logResult.ToLineNum != 2 || !logResult.End {
		t.Fatalf("unexpected logDateTime result: %+v", logResult)
	}
}

func TestSampleExecutorLogPersistsToFile(t *testing.T) {
	logDir := t.TempDir()
	server := NewSampleServer(SampleConfig{Token: "token", LogDir: logDir})
	run := postExecutor(t, server, "/run", `{"jobId":11,"logId":111,"executorBlockStrategy":"SERIAL_EXECUTION"}`)
	if run.Code != 200 {
		t.Fatalf("unexpected run response: %+v", run)
	}
	logPath := filepath.Join(logDir, "111.log")
	content, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	if !strings.Contains(text, "sample handler start") || !strings.Contains(text, "sample handler executed") {
		t.Fatalf("unexpected file log content: %q", text)
	}

	restarted := NewSampleServer(SampleConfig{Token: "token", LogDir: logDir})
	logResult := postExecutorLog(t, restarted, `{"logId":111,"fromLineNum":2}`)
	if logResult.Code != 200 || logResult.Content != "sample handler executed" || logResult.FromLineNum != 2 || logResult.ToLineNum != 2 || !logResult.End {
		t.Fatalf("unexpected persisted log result: %+v", logResult)
	}
}

func TestSampleExecutorRunsGlueShellSource(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	run := postExecutor(t, server, "/run", `{"jobId":7,"logId":77,"executorBlockStrategy":"SERIAL_EXECUTION","glueType":"GLUE_SHELL","glueSource":"echo glue-output"}`)
	if run.Code != 200 || !strings.Contains(run.Msg, "GLUE_SHELL executed") {
		t.Fatalf("unexpected glue shell response: %+v", run)
	}
	logResult := postExecutorLog(t, server, `{"logId":77,"fromLineNum":1}`)
	if logResult.Code != 200 || !strings.Contains(logResult.Content, "glue-output") {
		t.Fatalf("expected glue output in log: %+v", logResult)
	}
}

func TestSampleExecutorAcceptsGluePython2Runtime(t *testing.T) {
	runtime, ok := glueRuntimeSpec("GLUE_PYTHON2")
	if !ok {
		t.Fatal("expected GLUE_PYTHON2 runtime to be supported")
	}
	if runtime.command != "python2" {
		t.Fatalf("unexpected python2 runtime command: %+v", runtime)
	}
}

func TestSampleExecutorAcceptsGlueGroovyRuntime(t *testing.T) {
	runtime, ok := glueRuntimeSpec("GLUE_GROOVY")
	if !ok {
		t.Fatal("expected GLUE_GROOVY runtime to be supported")
	}
	if runtime.command != "groovy" {
		t.Fatalf("unexpected groovy runtime command: %+v", runtime)
	}
	if len(runtime.args) != 1 || runtime.args[0] != "-" {
		t.Fatalf("unexpected groovy runtime args: %+v", runtime)
	}
}

func TestSampleExecutorReportsGlueShellFailure(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	run := postExecutor(t, server, "/run", `{"jobId":8,"logId":88,"executorBlockStrategy":"SERIAL_EXECUTION","glueType":"GLUE_SHELL","glueSource":"echo before-fail\nexit 3"}`)
	if run.Code != 500 || !strings.Contains(run.Msg, "before-fail") {
		t.Fatalf("unexpected glue shell failure response: %+v", run)
	}
	logResult := postExecutorLog(t, server, `{"logId":88,"fromLineNum":1}`)
	if logResult.Code != 200 || !strings.Contains(logResult.Content, "before-fail") {
		t.Fatalf("expected failure output in log: %+v", logResult)
	}
}

func TestSampleExecutorRejectsEmptyGlueSource(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	run := postExecutor(t, server, "/run", `{"jobId":9,"executorBlockStrategy":"SERIAL_EXECUTION","glueType":"GLUE_SHELL"}`)
	if run.Code != 500 || !strings.Contains(run.Msg, "empty") {
		t.Fatalf("unexpected empty glue response: %+v", run)
	}
}

func TestSampleExecutorValidatesGlueRuntime(t *testing.T) {
	_, err := commandForGlueRuntime(t.Context(), glueRuntime{glueType: "GLUE_PYTHON", command: "python3"}, func(string) (string, error) {
		return "", errors.New("python3 not found")
	})
	if err == nil || !strings.Contains(err.Error(), "python3 not found") {
		t.Fatalf("expected missing runtime error, got %v", err)
	}
}

func TestSampleExecutorGlueRespectsExecutorTimeout(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	started := time.Now()
	run := postExecutorWithTimeout(t, server, "/run", `{"jobId":10,"logId":100,"executorBlockStrategy":"SERIAL_EXECUTION","executorTimeout":1,"glueType":"GLUE_SHELL","glueSource":"sleep 2\necho should-not-run"}`, 3000)
	if run.Code != 500 || !strings.Contains(run.Msg, "job killed") {
		t.Fatalf("unexpected timeout response: %+v", run)
	}
	if time.Since(started) > 1500*time.Millisecond {
		t.Fatalf("GLUE timeout took too long: %s", time.Since(started))
	}
}

func TestSampleExecutorRegistersToAdmin(t *testing.T) {
	var calls atomic.Int32
	done := make(chan protocol.RegistryParam, 1)
	admin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/executor/registry" {
			t.Fatalf("unexpected registry path: %s", r.URL.Path)
		}
		if r.Header.Get("XXL-JOB-ACCESS-TOKEN") != "token" {
			t.Fatalf("unexpected registry token: %s", r.Header.Get("XXL-JOB-ACCESS-TOKEN"))
		}
		var req protocol.RegistryParam
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		calls.Add(1)
		select {
		case done <- req:
		default:
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"success"}`))
	}))
	defer admin.Close()

	server := NewSampleServer(SampleConfig{
		Addr:             ":9999",
		AppName:          "sample-executor",
		Token:            "token",
		AdminURL:         admin.URL,
		RegistryInterval: 20 * time.Millisecond,
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server.StartRegistryLoop(ctx, slogDiscard())

	var req protocol.RegistryParam
	select {
	case req = <-done:
	case <-time.After(time.Second):
		t.Fatal("expected registry call")
	}
	if req.RegistryGroup != "EXECUTOR" || req.RegistryKey != "sample-executor" || req.RegistryValue != "http://127.0.0.1:9999" {
		t.Fatalf("unexpected registry payload: %+v", req)
	}
	time.Sleep(50 * time.Millisecond)
	if calls.Load() < 2 {
		t.Fatalf("expected periodic registry refresh, got %d call(s)", calls.Load())
	}
}

type executorReturn struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

type executorLogReturn struct {
	Code        int    `json:"code"`
	Content     string `json:"content"`
	FromLineNum int    `json:"fromLineNum"`
	ToLineNum   int    `json:"toLineNum"`
	End         bool   `json:"end"`
}

func postExecutor(t *testing.T, server *SampleServer, path string, body string) executorReturn {
	return postExecutorWithTimeout(t, server, path, body, 1000)
}

func postExecutorWithTimeout(t *testing.T, server *SampleServer, path string, body string, timeout int) executorReturn {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("XXL-JOB-ACCESS-TOKEN", "token")
	resp, err := server.app.Test(req, timeout)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var ret executorReturn
	if err := json.NewDecoder(resp.Body).Decode(&ret); err != nil {
		t.Fatal(err)
	}
	return ret
}

func postExecutorLog(t *testing.T, server *SampleServer, body string) executorLogReturn {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, "/log", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("XXL-JOB-ACCESS-TOKEN", "token")
	resp, err := server.app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var ret executorLogReturn
	if err := json.NewDecoder(resp.Body).Decode(&ret); err != nil {
		t.Fatal(err)
	}
	return ret
}

func TestSampleServerAcceptsLegacyExecutorTokenHeader(t *testing.T) {
	server := NewSampleServer(SampleConfig{Token: "token"})
	req, err := http.NewRequest(http.MethodPost, "/beat", bytes.NewBufferString(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Executor-Token", "token")
	resp, err := server.app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var ret executorReturn
	if err := json.NewDecoder(resp.Body).Decode(&ret); err != nil {
		t.Fatal(err)
	}
	if ret.Code != 200 || ret.Msg != "success" {
		t.Fatalf("unexpected response: %+v", ret)
	}
}

func waitForBusy(t *testing.T, server *SampleServer, jobID int64) {
	t.Helper()
	body := `{"jobId":` + strconvFormatInt(jobID) + `}`
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		ret := postExecutor(t, server, "/idleBeat", body)
		if ret.Code == 500 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("job %d did not become busy", jobID)
}

func strconvFormatInt(value int64) string {
	return strconv.FormatInt(value, 10)
}

func slogDiscard() *slog.Logger {
	return slog.New(slog.NewTextHandler(bytes.NewBuffer(nil), nil))
}
