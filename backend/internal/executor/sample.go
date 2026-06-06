package executor

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/qingfang/go-job/backend/pkg/protocol"
)

type SampleConfig struct {
	Addr    string
	AppName string
	Token   string
}

type SampleServer struct {
	cfg     SampleConfig
	app     *fiber.App
	mu      sync.Mutex
	running map[int64]*runningJob
	logs    map[int64][]string
}

type runningJob struct {
	done   chan struct{}
	cancel context.CancelFunc
}

func NewSampleServer(cfg SampleConfig) *SampleServer {
	app := fiber.New(fiber.Config{AppName: "go-job-executor-sample"})
	s := &SampleServer{cfg: cfg, app: app, running: map[int64]*runningJob{}, logs: map[int64][]string{}}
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
	_, busy := s.running[param.JobID]
	s.mu.Unlock()
	if busy {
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
	for {
		s.mu.Lock()
		current := s.running[param.JobID]
		if current == nil {
			ctx, cancel := context.WithCancel(context.Background())
			state := &runningJob{done: make(chan struct{}), cancel: cancel}
			s.running[param.JobID] = state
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
			state := &runningJob{done: make(chan struct{}), cancel: cancel}
			s.running[param.JobID] = state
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
	current := s.running[param.JobID]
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
	defer func() {
		s.mu.Lock()
		if s.running[param.JobID] == state {
			delete(s.running, param.JobID)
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
	if isGlueScript(param.GlueType) {
		code, msg := s.executeGlue(ctx, param)
		return c.JSON(fiber.Map{"code": code, "msg": msg})
	}
	s.appendLog(param.LogID, "sample handler executed")
	return c.JSON(fiber.Map{"code": 200, "msg": "sample handler executed"})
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
	switch strings.ToUpper(strings.TrimSpace(glueType)) {
	case "GLUE_SHELL":
		return exec.CommandContext(ctx, "/bin/sh"), "GLUE_SHELL", true
	case "GLUE_PYTHON":
		return exec.CommandContext(ctx, "python3"), "GLUE_PYTHON", true
	case "GLUE_NODEJS":
		return exec.CommandContext(ctx, "node"), "GLUE_NODEJS", true
	case "GLUE_PHP":
		return exec.CommandContext(ctx, "php"), "GLUE_PHP", true
	case "GLUE_POWERSHELL":
		return exec.CommandContext(ctx, "pwsh", "-NoProfile", "-Command", "-"), "GLUE_POWERSHELL", true
	default:
		return nil, "", false
	}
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
	s.mu.Lock()
	lines := append([]string(nil), s.logs[param.LogID]...)
	s.mu.Unlock()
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

func (s *SampleServer) Addr() string {
	return s.cfg.Addr
}

func (s *SampleServer) Listen() error {
	return s.app.Listen(s.cfg.Addr)
}

func (s *SampleServer) auth(c *fiber.Ctx) error {
	if s.cfg.Token != "" && c.Get("XXL-JOB-ACCESS-TOKEN") != s.cfg.Token {
		return c.Status(401).JSON(fiber.Map{"code": 401, "msg": "执行器鉴权失败"})
	}
	return c.Next()
}
