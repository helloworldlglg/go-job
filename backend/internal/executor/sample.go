package executor

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	executorclient "github.com/qingfang/go-job/backend/pkg/client"
	"github.com/qingfang/go-job/backend/pkg/protocol"
)

type SampleConfig struct {
	Addr               string
	AppName            string
	Token              string
	AdminURL           string
	LogDir             string
	RegistryInterval   time.Duration
	RegistryHTTPClient *http.Client
}

type SampleServer struct {
	cfg     SampleConfig
	app     *fiber.App
	mu      sync.Mutex
	running map[string]*runningJob
	logs    map[int64][]string
	failOnce map[string]bool
	cancel  context.CancelFunc
}

type runningJob struct {
	key    string
	done   chan struct{}
	cancel context.CancelFunc
}

type glueRuntime struct {
	glueType string
	command  string
	args     []string
}

func runningKey(jobID, logID int64) string {
	return fmt.Sprintf("%d:%d", jobID, logID)
}

func NewSampleServer(cfg SampleConfig) *SampleServer {
	app := fiber.New(fiber.Config{AppName: "go-job-executor-sample"})
	s := &SampleServer{cfg: cfg, app: app, running: map[string]*runningJob{}, logs: map[int64][]string{}, failOnce: map[string]bool{}}
	app.Post("/beat", s.auth, func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"code": 200, "msg": "success"})
	})
	app.Post("/idleBeat", s.auth, s.idleBeat)
	app.Post("/run", s.auth, s.run)
	app.Post("/kill", s.auth, s.kill)
	app.Post("/log", s.auth, s.log)
	return s
}

func (s *SampleServer) idleBeat(c *fiber.Ctx) error {
	var param protocol.IdleBeatParam
	if err := c.BodyParser(&param); err != nil {
		return c.JSON(fiber.Map{"code": 500, "msg": "invalid idleBeat param"})
	}
	s.mu.Lock()
	current := s.running[runningKey(param.JobID, param.LogID)]
	if current == nil {
		current = s.running[runningKey(param.JobID, 0)]
	}
	if current == nil {
		for key, state := range s.running {
			if state == nil {
				continue
			}
			if strings.HasSuffix(key, ":0") {
				current = state
				break
			}
		}
	}
	s.mu.Unlock()
	if current != nil {
		return c.JSON(fiber.Map{"code": 500, "msg": "job is running"})
	}
	return c.JSON(fiber.Map{"code": 200, "msg": "success"})
}

func (s *SampleServer) run(c *fiber.Ctx) error {
	var param protocol.TriggerParam
	if err := c.BodyParser(&param); err != nil {
		return c.JSON(fiber.Map{"code": 500, "msg": "invalid trigger param"})
	}
	strategy := strings.ToUpper(strings.TrimSpace(param.ExecutorBlockStrategy))
	key := runningKey(param.JobID, param.LogID)
	jobKey := runningKey(param.JobID, 0)
	for {
		s.mu.Lock()
		current := s.running[key]
		if current == nil {
			current = s.running[jobKey]
		}
		if current == nil {
			ctx, cancel := context.WithCancel(context.Background())
			state := &runningJob{key: key, done: make(chan struct{}), cancel: cancel}
			s.running[key] = state
			s.running[jobKey] = state
			s.mu.Unlock()
			return s.execute(c, param, state, ctx)
		}
		switch strategy {
		case "DISCARD_LATER":
			s.mu.Unlock()
			return c.JSON(fiber.Map{"code": 500, "msg": "block strategy effect: DISCARD_LATER"})
		case "COVER_EARLY":
			current.cancel()
			ctx, cancel := context.WithCancel(context.Background())
			state := &runningJob{key: key, done: make(chan struct{}), cancel: cancel}
			s.running[key] = state
			s.running[jobKey] = state
			s.mu.Unlock()
			return s.execute(c, param, state, ctx)
		default:
			done := current.done
			s.mu.Unlock()
			<-done
		}
	}
}

func (s *SampleServer) kill(c *fiber.Ctx) error {
	var param protocol.KillParam
	if err := c.BodyParser(&param); err != nil {
		return c.JSON(fiber.Map{"code": 500, "msg": "invalid kill param"})
	}
	s.mu.Lock()
	key := runningKey(param.JobID, param.LogID)
	current := s.running[key]
	if current == nil {
		current = s.running[runningKey(param.JobID, 0)]
	}
	if current == nil {
		s.mu.Unlock()
		return c.JSON(fiber.Map{"code": 500, "msg": "job is not running"})
	}
	current.cancel()
	s.mu.Unlock()
	return c.JSON(fiber.Map{"code": 200, "msg": "success"})
}

func (s *SampleServer) execute(c *fiber.Ctx, param protocol.TriggerParam, state *runningJob, ctx context.Context) error {
	s.appendLog(param.LogID, "sample handler start")
	if param.ExecutorTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(param.ExecutorTimeout)*time.Second)
		defer cancel()
	}
	defer func() {
		s.mu.Lock()
		if s.running[state.key] == state {
			delete(s.running, state.key)
		}
		jobKey := runningKey(param.JobID, 0)
		if s.running[jobKey] == state {
			delete(s.running, jobKey)
		}
		close(state.done)
		s.mu.Unlock()
	}()
	duration := sampleRunDuration(param.ExecutorParams)
	if duration > 0 {
		select {
		case <-time.After(duration):
		case <-ctx.Done():
			s.appendLog(param.LogID, "sample handler killed")
			return c.JSON(fiber.Map{"code": 500, "msg": "job killed"})
		}
	}
	if failOnceKey := sampleFailOnceKey(param.ExecutorParams); failOnceKey != "" && s.shouldFailOnce(failOnceKey) {
		msg := "sample handler failed once"
		s.appendLog(param.LogID, msg)
		return c.JSON(fiber.Map{"code": 500, "msg": msg})
	}
	if isGlueScript(param.GlueType) {
		code, msg := s.executeGlue(ctx, param)
		return c.JSON(fiber.Map{"code": code, "msg": msg})
	}
	s.appendLog(param.LogID, "sample handler executed")
	return c.JSON(fiber.Map{"code": 200, "msg": "sample handler executed"})
}

func (s *SampleServer) shouldFailOnce(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failOnce[key] {
		return false
	}
	s.failOnce[key] = true
	return true
}

func (s *SampleServer) executeGlue(ctx context.Context, param protocol.TriggerParam) (int, string) {
	if strings.TrimSpace(param.GlueSource) == "" {
		s.appendLog(param.LogID, "GLUE source is empty")
		return 500, "GLUE source is empty"
	}
	cmd, display, ok := glueCommand(ctx, param.GlueType)
	if !ok {
		msg := fmt.Sprintf("unsupported GLUE type: %s", param.GlueType)
		s.appendLog(param.LogID, msg)
		return 500, msg
	}
	if cmd == nil {
		s.appendLog(param.LogID, display)
		return 500, display
	}
	cmd.Stdin = strings.NewReader(param.GlueSource)
	output, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(output))
	if text != "" {
		s.appendLog(param.LogID, text)
	}
	if ctx.Err() != nil {
		s.appendLog(param.LogID, "GLUE script killed")
		return 500, "job killed"
	}
	if err != nil {
		msg := fmt.Sprintf("%s failed: %s", display, err.Error())
		if text != "" {
			msg += ": " + text
		}
		s.appendLog(param.LogID, msg)
		return 500, msg
	}
	msg := fmt.Sprintf("%s executed", display)
	s.appendLog(param.LogID, msg)
	return 200, msg
}

func isGlueScript(glueType string) bool {
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(glueType)), "GLUE_")
}

func glueCommand(ctx context.Context, glueType string) (*exec.Cmd, string, bool) {
	runtime, ok := glueRuntimeSpec(glueType)
	if !ok {
		return nil, "", false
	}
	cmd, err := commandForGlueRuntime(ctx, runtime, exec.LookPath)
	if err != nil {
		return nil, fmt.Sprintf("%s runtime unavailable: %s", runtime.glueType, err.Error()), true
	}
	return cmd, runtime.glueType, true
}

func glueRuntimeSpec(glueType string) (glueRuntime, bool) {
	switch strings.ToUpper(strings.TrimSpace(glueType)) {
	case "GLUE_GROOVY":
		return glueRuntime{glueType: "GLUE_GROOVY", command: "groovy", args: []string{"-"}}, true
	case "GLUE_SHELL":
		return glueRuntime{glueType: "GLUE_SHELL", command: "/bin/sh"}, true
	case "GLUE_PYTHON":
		return glueRuntime{glueType: "GLUE_PYTHON", command: "python3"}, true
	case "GLUE_PYTHON2":
		return glueRuntime{glueType: "GLUE_PYTHON2", command: "python2"}, true
	case "GLUE_NODEJS":
		return glueRuntime{glueType: "GLUE_NODEJS", command: "node"}, true
	case "GLUE_PHP":
		return glueRuntime{glueType: "GLUE_PHP", command: "php"}, true
	case "GLUE_POWERSHELL":
		return glueRuntime{glueType: "GLUE_POWERSHELL", command: "pwsh", args: []string{"-NoProfile", "-Command", "-"}}, true
	default:
		return glueRuntime{}, false
	}
}

func commandForGlueRuntime(ctx context.Context, runtime glueRuntime, lookPath func(string) (string, error)) (*exec.Cmd, error) {
	commandPath, err := lookPath(runtime.command)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, commandPath, runtime.args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 100 * time.Millisecond
	return cmd, nil
}

func (s *SampleServer) log(c *fiber.Ctx) error {
	var param protocol.LogParam
	if err := c.BodyParser(&param); err != nil {
		return c.JSON(fiber.Map{"code": 500, "msg": "invalid log param"})
	}
	fromLineNum := param.FromLineNum
	if fromLineNum < 1 {
		fromLineNum = 1
	}
	lines := s.readLogLines(param.LogID)
	if len(lines) == 0 {
		lines = []string{"sample log"}
	}
	content := ""
	toLineNum := fromLineNum - 1
	if fromLineNum <= len(lines) {
		content = strings.Join(lines[fromLineNum-1:], "\n")
		toLineNum = len(lines)
	}
	return c.JSON(fiber.Map{
		"code":        200,
		"content":     content,
		"fromLineNum": fromLineNum,
		"toLineNum":   toLineNum,
		"end":         true,
	})
}

func (s *SampleServer) appendLog(logID int64, line string) {
	if logID <= 0 {
		return
	}
	s.mu.Lock()
	s.logs[logID] = append(s.logs[logID], line)
	s.mu.Unlock()
	if err := s.appendLogFile(logID, line); err != nil {
		slog.Default().Warn("示例执行器写入日志文件失败", "logId", logID, "err", err)
	}
}

func (s *SampleServer) readLogLines(logID int64) []string {
	if lines, ok := s.readLogFileLines(logID); ok {
		return lines
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.logs[logID]...)
}

func (s *SampleServer) appendLogFile(logID int64, line string) error {
	logPath := s.logFilePath(logID)
	if logPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(line + "\n")
	return err
}

func (s *SampleServer) readLogFileLines(logID int64) ([]string, bool) {
	logPath := s.logFilePath(logID)
	if logPath == "" {
		return nil, false
	}
	file, err := os.Open(logPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false
		}
		slog.Default().Warn("示例执行器读取日志文件失败", "logId", logID, "err", err)
		return nil, false
	}
	defer file.Close()
	lines := make([]string, 0, 16)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		slog.Default().Warn("示例执行器扫描日志文件失败", "logId", logID, "err", err)
		return nil, false
	}
	return lines, true
}

func (s *SampleServer) logFilePath(logID int64) string {
	if logID <= 0 {
		return ""
	}
	logDir := strings.TrimSpace(s.cfg.LogDir)
	if logDir == "" {
		return ""
	}
	return filepath.Join(logDir, fmt.Sprintf("%d.log", logID))
}

func sampleRunDuration(params string) time.Duration {
	for _, part := range strings.FieldsFunc(params, func(r rune) bool {
		return r == '&' || r == ',' || r == ';' || r == '\n' || r == '\r'
	}) {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || strings.TrimSpace(key) != "sleepMillis" {
			continue
		}
		millis, err := strconv.Atoi(strings.TrimSpace(value))
		if err == nil && millis > 0 {
			return time.Duration(millis) * time.Millisecond
		}
	}
	return 0
}

func sampleFailOnceKey(params string) string {
	for _, part := range strings.FieldsFunc(params, func(r rune) bool {
		return r == '&' || r == ',' || r == ';' || r == '\n' || r == '\r'
	}) {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || strings.TrimSpace(key) != "failOnceKey" {
			continue
		}
		return strings.TrimSpace(value)
	}
	return ""
}

func (s *SampleServer) Addr() string {
	return s.cfg.Addr
}

func (s *SampleServer) Listen() error {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.startRegistryLoopWithContext(ctx, slog.Default())
	return s.app.Listen(s.cfg.Addr)
}

func (s *SampleServer) Shutdown() error {
	if s.cancel != nil {
		s.cancel()
	}
	return s.app.Shutdown()
}

func (s *SampleServer) StartRegistryLoop(ctx context.Context, logger *slog.Logger) {
	s.startRegistryLoopWithContext(ctx, logger)
}

func (s *SampleServer) startRegistryLoop() {
	s.startRegistryLoopWithContext(context.Background(), slog.Default())
}

func (s *SampleServer) startRegistryLoopWithContext(ctx context.Context, logger *slog.Logger) {
	if strings.TrimSpace(s.cfg.AdminURL) == "" || strings.TrimSpace(s.cfg.AppName) == "" {
		return
	}
	interval := s.cfg.RegistryInterval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	go func() {
		s.registerOnce(logger)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.registerOnce(logger)
			}
		}
	}()
}

func (s *SampleServer) registerOnce(logger *slog.Logger) {
	address := executorPublicAddress(s.cfg.Addr)
	if address == "" {
		return
	}
	client := executorclient.ExecutorClient{
		BaseURL: strings.TrimRight(s.cfg.AdminURL, "/"),
		Token:   s.cfg.Token,
		Client:  s.cfg.RegistryHTTPClient,
	}
	ret, err := client.Registry(protocol.RegistryParam{
		RegistryGroup: "EXECUTOR",
		RegistryKey:   s.cfg.AppName,
		RegistryValue: address,
	})
	if err != nil {
		logger.Warn("示例执行器注册失败", "err", err, "adminURL", s.cfg.AdminURL, "appName", s.cfg.AppName, "address", address)
		return
	}
	if ret.Code != 200 {
		logger.Warn("示例执行器注册返回非成功", "code", ret.Code, "msg", ret.Msg, "adminURL", s.cfg.AdminURL, "appName", s.cfg.AppName, "address", address)
	}
}

func executorPublicAddress(addr string) string {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return trimmed
	}
	if strings.HasPrefix(trimmed, ":") {
		return "http://127.0.0.1" + trimmed
	}
	if strings.Contains(trimmed, "://") {
		return trimmed
	}
	return "http://" + trimmed
}

func (s *SampleServer) auth(c *fiber.Ctx) error {
	token := c.Get("XXL-JOB-ACCESS-TOKEN")
	if token == "" {
		token = c.Get("X-Executor-Token")
	}
	if s.cfg.Token != "" && token != s.cfg.Token {
		return c.Status(401).JSON(fiber.Map{"code": 401, "msg": "执行器鉴权失败"})
	}
	return c.Next()
}
