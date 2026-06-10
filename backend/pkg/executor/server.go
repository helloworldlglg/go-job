package executor

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os/exec"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/qingfang/go-job/backend/pkg/protocol"
)

// ServerConfig configures the embeddable executor HTTP server.
type ServerConfig struct {
	Addr                   string
	RegistryAddress        string
	AppName                string
	Token                  string
	AdminURL               string
	LogDir                 string
	LogRetentionDays       int
	App                    *fiber.App
	HandlerRegistry        *HandlerRegistry
	LogStore               LogStore
	RegistryInterval       time.Duration
	RegistryHTTPClient     *http.Client
	ShutdownGracePeriod    time.Duration
	CallbackQueueCapacity  int
	CallbackRetryInterval  time.Duration
	Logger                 *slog.Logger
	StartLogLine           string
	EnableSleepMillisParam bool
	EnableFailOnceParam    bool
}

// Server exposes upstream-like executor endpoints for Go handlers.
type Server struct {
	cfg            ServerConfig
	app            *fiber.App
	mu             sync.Mutex
	running        map[string]*runningJob
	queuedLogIDs   map[string]*runningJob
	idleJobThreads map[int64]time.Time
	nextRunSeq     uint64
	failOnce       map[string]bool
	handlers       *HandlerRegistry
	logStore       LogStore
	cancel         context.CancelFunc
	logger         *slog.Logger
	stopOnce       sync.Once

	callbackMu        sync.RWMutex
	callbackQueue     *callbackQueue
	callbackCancel    context.CancelFunc
	callbackDone      chan struct{}
	callbackActive    bool
	callbackStartOnce sync.Once
	callbackStopOnce  sync.Once

	registryMu      sync.RWMutex
	registryAddress string
}

type runningJob struct {
	key             string
	done            chan struct{}
	cancel          context.CancelFunc
	stopReason      string
	glueType        string
	executorHandler string
	glueUpdatetime  int64
}

const executorKillReason = "scheduling center kill job."
const executorShutdownReason = "web container destroy and kill the job."
const defaultExecutorShutdownGracePeriod = 5 * time.Second
const maxExecutorHandleMsgRunes = 50000
const defaultExecutorCallbackRetryInterval = 30 * time.Second
const defaultExecutorIdleJobThreadRetention = 90 * time.Second

type callbackQueue struct {
	mu     sync.Mutex
	items  []protocol.HandleCallbackParam
	signal chan struct{}
}

func newCallbackQueue() *callbackQueue {
	return &callbackQueue{
		signal: make(chan struct{}, 1),
	}
}

func (q *callbackQueue) push(item protocol.HandleCallbackParam) {
	if q == nil {
		return
	}
	q.mu.Lock()
	q.items = append(q.items, item)
	q.mu.Unlock()
	q.notify()
}

func (q *callbackQueue) drain() []protocol.HandleCallbackParam {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.items) == 0 {
		return nil
	}
	batch := q.items
	q.items = nil
	return batch
}

func (q *callbackQueue) waitBatch(ctx context.Context) []protocol.HandleCallbackParam {
	for {
		if batch := q.drain(); len(batch) > 0 {
			return batch
		}
		select {
		case <-q.signal:
		case <-ctx.Done():
			return q.drain()
		}
	}
}

func (q *callbackQueue) notify() {
	select {
	case q.signal <- struct{}{}:
	default:
	}
}

func runningKilledMessage(reason string) string {
	return normalizeStopReason(reason) + " [job running, killed]"
}

func queuedKilledMessage(reason string) string {
	return normalizeStopReason(reason) + " [job not executed, in the job queue, killed.]"
}

func normalizeStopReason(reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return executorKillReason
	}
	return reason
}

func interruptedExecutionMessage(ctx context.Context, reason string) string {
	if ctx.Err() == context.DeadlineExceeded {
		return "job execute timeout "
	}
	return runningKilledMessage(reason)
}

func executorStartBanner(param protocol.TriggerParam) string {
	return "<br>----------- xxl-job job execute start -----------<br>----------- Param:" + param.ExecutorParams
}

func executorTimeoutBanner() string {
	return "<br>----------- xxl-job job execute timeout"
}

func executorStopBanner(reason string) string {
	return "<br>----------- JobThread toStop, stopReason:" + normalizeStopReason(reason)
}

func executorFinishBanner(code int, msg string) string {
	return fmt.Sprintf("<br>----------- xxl-job job execute end(finish) -----------<br>----------- Result: handleCode=%d, handleMsg = %s", code, msg)
}

func executorExceptionMessage(recovered interface{}) string {
	return fmt.Sprintf("%v\n%s", recovered, string(debug.Stack()))
}

func executorErrorBanner(msg string) string {
	return "<br>----------- JobThread Exception:" + msg + "<br>----------- xxl-job job execute end(error) -----------"
}

func executorRequestError(err error) fiber.Map {
	return fiber.Map{"code": protocol.ReturnFailCode, "msg": "request error:" + err.Error()}
}

func parseExecutorRequest(c *fiber.Ctx, out interface{}) error {
	return json.Unmarshal(c.Body(), out)
}

func normalizeExecutorHandleResult(code int, msg string) (int, string) {
	if code <= 0 {
		return protocol.ReturnFailCode, "job handle result lost."
	}
	runes := []rune(msg)
	if len(runes) > maxExecutorHandleMsgRunes {
		msg = string(runes[:maxExecutorHandleMsgRunes]) + "..."
	}
	return code, msg
}

func executorCallbackRetryInterval(configured time.Duration) time.Duration {
	if configured <= 0 {
		return defaultExecutorCallbackRetryInterval
	}
	return configured
}

func runningKey(jobID, logID int64) string {
	return fmt.Sprintf("%d:%d", jobID, logID)
}

func runningKeyPrefix(jobID int64) string {
	return fmt.Sprintf("%d:", jobID)
}

func queuedLogKey(jobID, logID int64) string {
	return runningKey(jobID, logID)
}

func newRunningJob(key string, param protocol.TriggerParam, cancel context.CancelFunc) *runningJob {
	return &runningJob{
		key:             key,
		done:            make(chan struct{}),
		cancel:          cancel,
		glueType:        strings.ToUpper(strings.TrimSpace(param.GlueType)),
		executorHandler: strings.TrimSpace(param.ExecutorHandler),
		glueUpdatetime:  param.GlueUpdatetime,
	}
}

func (s *Server) nextRunningKeyLocked(param protocol.TriggerParam) string {
	base := runningKey(param.JobID, param.LogID)
	if s.running[base] == nil {
		return base
	}
	for {
		s.nextRunSeq++
		key := fmt.Sprintf("%s#%d", base, s.nextRunSeq)
		if s.running[key] == nil {
			return key
		}
	}
}

func (s *Server) queueTriggerLogIDLocked(param protocol.TriggerParam, state *runningJob) bool {
	if param.LogID <= 0 {
		return true
	}
	key := queuedLogKey(param.JobID, param.LogID)
	if s.queuedLogIDs[key] != nil {
		return false
	}
	s.queuedLogIDs[key] = state
	return true
}

func (s *Server) clearQueuedTriggerLogID(param protocol.TriggerParam, state *runningJob) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearQueuedTriggerLogIDLocked(param, state)
}

func (s *Server) clearQueuedTriggerLogIDLocked(param protocol.TriggerParam, state *runningJob) {
	if param.LogID <= 0 {
		return
	}
	key := queuedLogKey(param.JobID, param.LogID)
	if s.queuedLogIDs[key] == state {
		delete(s.queuedLogIDs, key)
	}
}

func (s *Server) clearQueuedJobLogIDsLocked(jobID int64) {
	prefix := runningKeyPrefix(jobID)
	for key := range s.queuedLogIDs {
		if strings.HasPrefix(key, prefix) {
			delete(s.queuedLogIDs, key)
		}
	}
}

func (j *runningJob) sameTriggerIdentity(param protocol.TriggerParam) bool {
	if j == nil {
		return false
	}
	glueType := strings.ToUpper(strings.TrimSpace(param.GlueType))
	if j.glueType != glueType {
		return false
	}
	if glueType == "BEAN" {
		return j.executorHandler == strings.TrimSpace(param.ExecutorHandler)
	}
	if IsGlueGroovy(glueType) || IsGlueScript(glueType) {
		return j.glueUpdatetime == param.GlueUpdatetime
	}
	return true
}

func (j *runningJob) identityChangeReason(param protocol.TriggerParam) string {
	if j == nil || j.glueType == "BEAN" || strings.EqualFold(param.GlueType, "BEAN") {
		return "change jobhandler or glue type, and terminate the old job thread."
	}
	return "change job source or glue type, and terminate the old job thread."
}

// NewServer creates an executor server and registers the upstream executor
// endpoints on the configured Fiber app.
func NewServer(cfg ServerConfig) *Server {
	app := cfg.App
	if app == nil {
		appName := "go-job-executor"
		if strings.TrimSpace(cfg.AppName) != "" {
			appName = cfg.AppName
		}
		app = fiber.New(fiber.Config{AppName: appName, BodyLimit: 5 * 1024 * 1024})
	}
	handlers := cfg.HandlerRegistry
	if handlers == nil {
		handlers = NewHandlerRegistry()
	}
	logStore := cfg.LogStore
	if logStore == nil {
		logStore = NewDefaultLogStore(cfg.LogDir)
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{
		cfg:            cfg,
		app:            app,
		running:        map[string]*runningJob{},
		queuedLogIDs:   map[string]*runningJob{},
		idleJobThreads: map[int64]time.Time{},
		failOnce:       map[string]bool{},
		handlers:       handlers,
		logStore:       logStore,
		logger:         logger,
		callbackQueue:  newCallbackQueue(),
	}
	app.Post("/beat", s.auth, s.rawURI("/beat"), func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"code": 200, "msg": "Success"})
	})
	app.Post("/idleBeat", s.auth, s.rawURI("/idleBeat"), s.idleBeat)
	app.Post("/run", s.auth, s.rawURI("/run"), s.run)
	app.Post("/kill", s.auth, s.rawURI("/kill"), s.kill)
	app.Post("/log", s.auth, s.rawURI("/log"), s.log)
	app.Use(s.fallback)
	return s
}

// App returns the Fiber application serving executor endpoints.
func (s *Server) App() *fiber.App {
	if s == nil {
		return nil
	}
	return s.app
}

// Handlers returns the server handler registry.
func (s *Server) Handlers() *HandlerRegistry {
	if s == nil {
		return nil
	}
	return s.handlers
}

// RegisterHandler registers a BEAN handler on the server registry.
func (s *Server) RegisterHandler(name string, handler HandlerFunc) error {
	if s == nil {
		return fmt.Errorf("executor server is nil")
	}
	return s.handlers.Register(name, handler)
}

func (s *Server) RegisterHandlerWithLifecycle(name string, handler HandlerFunc, lifecycle HandlerLifecycle) error {
	if s == nil {
		return fmt.Errorf("executor server is nil")
	}
	return s.handlers.RegisterWithLifecycle(name, handler, lifecycle)
}

func (s *Server) RegisterOrReplaceHandlerWithLifecycle(name string, handler HandlerFunc, lifecycle HandlerLifecycle) error {
	if s == nil {
		return fmt.Errorf("executor server is nil")
	}
	return s.handlers.RegisterOrReplaceWithLifecycle(name, handler, lifecycle)
}

func (s *Server) idleBeat(c *fiber.Ctx) error {
	var param protocol.IdleBeatParam
	if err := parseExecutorRequest(c, &param); err != nil {
		return c.JSON(executorRequestError(err))
	}
	s.mu.Lock()
	current := s.jobStateLocked(param.JobID, param.LogID)
	s.mu.Unlock()
	if current != nil {
		return c.JSON(fiber.Map{"code": 500, "msg": "job thread is running or has trigger queue."})
	}
	return c.JSON(fiber.Map{"code": 200, "msg": "Success"})
}

func (s *Server) run(c *fiber.Ctx) error {
	var param protocol.TriggerParam
	if err := parseExecutorRequest(c, &param); err != nil {
		return c.JSON(executorRequestError(err))
	}
	glueType := strings.ToUpper(strings.TrimSpace(param.GlueType))
	switch {
	case glueType == "BEAN":
		if _, ok := s.handlers.Load(param.ExecutorHandler); !ok {
			return c.JSON(fiber.Map{"code": 500, "msg": fmt.Sprintf("job handler [%s] not found.", param.ExecutorHandler)})
		}
	case IsGlueGroovy(glueType):
		if strings.TrimSpace(param.GlueSource) == "" {
			return c.JSON(fiber.Map{"code": 500, "msg": ">>>>>>>>>>> xxl-glue, loadNewInstance error, instance is null"})
		}
	case IsGlueScript(glueType):
		if _, ok := GlueRuntimeSpec(glueType); !ok {
			return c.JSON(fiber.Map{"code": 500, "msg": fmt.Sprintf("glueType[%s] is not valid.", param.GlueType)})
		}
	default:
		return c.JSON(fiber.Map{"code": 500, "msg": fmt.Sprintf("glueType[%s] is not valid.", param.GlueType)})
	}
	strategy := strings.ToUpper(strings.TrimSpace(param.ExecutorBlockStrategy))
	jobKey := runningKey(param.JobID, 0)

	s.mu.Lock()
	current := s.jobStateLocked(param.JobID, param.LogID)
	if current != nil && !current.sameTriggerIdentity(param) {
		s.cancelJobStatesLocked(param.JobID, current.identityChangeReason(param))
		current = nil
	}
	if current != nil && strategy == "DISCARD_LATER" {
		s.mu.Unlock()
		return c.JSON(fiber.Map{"code": 500, "msg": "block strategy effect：Discard Later"})
	}
	if current != nil && strategy == "COVER_EARLY" {
		s.cancelJobStatesLocked(param.JobID, "block strategy effect：Cover Early")
		current = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	key := s.nextRunningKeyLocked(param)
	state := newRunningJob(key, param, cancel)
	if !s.queueTriggerLogIDLocked(param, state) {
		s.mu.Unlock()
		cancel()
		return c.JSON(fiber.Map{"code": 500, "msg": fmt.Sprintf("repeate trigger job, logId:%d", param.LogID)})
	}
	delete(s.idleJobThreads, param.JobID)
	s.running[key] = state
	s.running[jobKey] = state
	s.mu.Unlock()
	go s.executeAsync(param, state, ctx, current)
	return c.JSON(fiber.Map{"code": 200, "msg": "Success"})
}

func (s *Server) kill(c *fiber.Ctx) error {
	var param protocol.KillParam
	if err := parseExecutorRequest(c, &param); err != nil {
		return c.JSON(executorRequestError(err))
	}
	s.mu.Lock()
	cancelled := s.cancelJobStatesLocked(param.JobID, executorKillReason)
	if cancelled == 0 {
		if s.consumeIdleJobThreadLocked(param.JobID) {
			s.mu.Unlock()
			return c.JSON(fiber.Map{"code": 200, "msg": "Success"})
		}
		s.mu.Unlock()
		return c.JSON(fiber.Map{"code": 200, "msg": "Success", "data": "job thread already killed."})
	}
	s.mu.Unlock()
	return c.JSON(fiber.Map{"code": 200, "msg": "Success"})
}

func (s *Server) executeAsync(param protocol.TriggerParam, state *runningJob, ctx context.Context, predecessor *runningJob) {
	if predecessor != nil {
		select {
		case <-predecessor.done:
		case <-ctx.Done():
			s.finishJob(param, state, 500, queuedKilledMessage(s.stopReason(state)))
			return
		}
		if ctx.Err() != nil {
			s.finishJob(param, state, 500, queuedKilledMessage(s.stopReason(state)))
			return
		}
		s.mu.Lock()
		if s.running[state.key] != state {
			s.mu.Unlock()
			s.finishJob(param, state, 500, queuedKilledMessage(s.stopReason(state)))
			return
		}
		s.mu.Unlock()
	}
	s.clearQueuedTriggerLogID(param, state)
	code, msg := s.execute(param, state, ctx)
	s.finishJob(param, state, code, msg)
}

func (s *Server) execute(param protocol.TriggerParam, state *runningJob, ctx context.Context) (code int, msg string) {
	s.appendLogParam(param, executorStartBanner(param))
	defer func() {
		if recovered := recover(); recovered != nil {
			if ctx.Err() != nil {
				s.appendLogParam(param, executorStopBanner(s.stopReason(state)))
			}
			code = protocol.ReturnFailCode
			msg = executorExceptionMessage(recovered)
			s.appendLogParam(param, executorErrorBanner(msg))
			return
		}
		s.appendLogParam(param, executorFinishBanner(code, msg))
	}()
	return s.executeCore(param, state, ctx)
}

func (s *Server) executeCore(param protocol.TriggerParam, state *runningJob, ctx context.Context) (int, string) {
	if s.cfg.StartLogLine != "" {
		s.appendLogParam(param, s.cfg.StartLogLine)
	}
	if param.ExecutorTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(param.ExecutorTimeout)*time.Second)
		defer cancel()
	}
	if s.cfg.EnableSleepMillisParam {
		duration := SleepMillisDuration(param.ExecutorParams)
		if duration > 0 {
			select {
			case <-time.After(duration):
			case <-ctx.Done():
				return s.interruptedExecutionResult(param, state, ctx)
			}
		}
	}
	if s.cfg.EnableFailOnceParam {
		if failOnceKey := ParamValue(param.ExecutorParams, "failOnceKey"); failOnceKey != "" && s.shouldFailOnce(failOnceKey) {
			msg := "sample handler failed once"
			s.appendLogParam(param, msg)
			return 500, msg
		}
	}
	if IsGlueGroovy(param.GlueType) {
		code, msg := s.executeGlueGroovy(ctx, param, state)
		return code, msg
	}
	if IsGlueScript(param.GlueType) {
		code, msg := s.executeGlue(ctx, param, state)
		return code, msg
	}
	handler, ok := s.handlers.Load(param.ExecutorHandler)
	if !ok {
		msg := fmt.Sprintf("job handler [%s] not found.", param.ExecutorHandler)
		s.appendLogParam(param, msg)
		return 500, msg
	}
	code, msg := handler(ctx, param, func(line string) {
		s.appendLogParam(param, line)
	})
	if ctx.Err() != nil {
		return s.interruptedExecutionResult(param, state, ctx)
	}
	code, msg = normalizeExecutorHandleResult(code, msg)
	if code == protocol.ReturnFailCode && msg == "job handle result lost." {
		s.appendLogParam(param, msg)
	}
	return code, msg
}

func (s *Server) interruptedExecutionResult(param protocol.TriggerParam, state *runningJob, ctx context.Context) (int, string) {
	reason := s.stopReason(state)
	if ctx.Err() == context.DeadlineExceeded {
		s.appendLogParam(param, executorTimeoutBanner())
		return protocol.ReturnTimeoutCode, interruptedExecutionMessage(ctx, reason)
	}
	s.appendLogParam(param, executorStopBanner(reason))
	return protocol.ReturnFailCode, runningKilledMessage(reason)
}

func (s *Server) finishJob(param protocol.TriggerParam, state *runningJob, code int, msg string) {
	s.mu.Lock()
	s.clearQueuedTriggerLogIDLocked(param, state)
	if s.running[state.key] == state {
		delete(s.running, state.key)
	}
	jobKey := runningKey(param.JobID, 0)
	if s.running[jobKey] == state {
		delete(s.running, jobKey)
	}
	close(state.done)
	if strings.TrimSpace(state.stopReason) == "" {
		s.markIdleJobThreadLocked(param.JobID)
	} else {
		delete(s.idleJobThreads, param.JobID)
	}
	s.mu.Unlock()
	s.callback(param, code, msg)
}

func (s *Server) callback(param protocol.TriggerParam, code int, msg string) {
	if strings.TrimSpace(s.cfg.AdminURL) == "" || param.LogID <= 0 {
		return
	}
	item := protocol.HandleCallbackParam{
		LogID:       param.LogID,
		LogDateTim:  param.LogDateTime,
		LogDateTime: param.LogDateTime,
		HandleCode:  code,
		HandleMsg:   msg,
	}
	if s.enqueueCallback(item) {
		return
	}
	s.sendCallbackBatch([]protocol.HandleCallbackParam{item})
}

func (s *Server) enqueueCallback(item protocol.HandleCallbackParam) bool {
	s.callbackMu.RLock()
	defer s.callbackMu.RUnlock()
	active := s.callbackActive
	queue := s.callbackQueue
	if !active || queue == nil {
		return false
	}
	queue.push(item)
	return true
}

func (s *Server) startCallbackWorker() {
	if s == nil || strings.TrimSpace(s.cfg.AdminURL) == "" {
		return
	}
	s.callbackStartOnce.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		s.callbackMu.Lock()
		s.callbackCancel = cancel
		s.callbackDone = make(chan struct{})
		s.callbackActive = true
		done := s.callbackDone
		s.callbackMu.Unlock()

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			s.runCallbackWorker(ctx)
		}()
		go func() {
			defer wg.Done()
			s.runCallbackRetryWorker(ctx)
		}()
		go func() {
			wg.Wait()
			close(done)
		}()
	})
}

func (s *Server) stopCallbackWorker() {
	if s == nil {
		return
	}
	s.callbackStopOnce.Do(func() {
		s.callbackMu.Lock()
		cancel := s.callbackCancel
		done := s.callbackDone
		s.callbackActive = false
		s.callbackMu.Unlock()
		if cancel != nil {
			cancel()
		}
		if done != nil {
			<-done
		}
	})
}

func (s *Server) runCallbackWorker(ctx context.Context) {
	queue := s.callbackQueue
	if queue == nil {
		return
	}
	for {
		batch := queue.waitBatch(ctx)
		if len(batch) > 0 {
			s.sendCallbackBatch(batch)
			continue
		}
		if ctx.Err() != nil {
			return
		}
	}
}

func (s *Server) runCallbackRetryWorker(ctx context.Context) {
	s.retryFailCallbackFiles()
	ticker := time.NewTicker(executorCallbackRetryInterval(s.cfg.CallbackRetryInterval))
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.retryFailCallbackFiles()
		case <-ctx.Done():
			return
		}
	}
}

func (s *Server) drainCallbackQueue() []protocol.HandleCallbackParam {
	if s == nil || s.callbackQueue == nil {
		return nil
	}
	return s.callbackQueue.drain()
}

func (s *Server) sendCallbackBatch(batch []protocol.HandleCallbackParam) {
	if len(batch) == 0 || strings.TrimSpace(s.cfg.AdminURL) == "" {
		return
	}
	attempts := New(Config{
		AdminURL:   s.cfg.AdminURL,
		Token:      s.cfg.Token,
		HTTPClient: s.cfg.RegistryHTTPClient,
	}).callbackAttempts(batch)
	var lastRet *protocol.ReturnT
	var lastErr error
	var lastBaseURL string
	for _, attempt := range attempts {
		lastBaseURL = attempt.BaseURL
		if attempt.Err != nil {
			lastRet = nil
			lastErr = attempt.Err
			s.logCallbackBatch(batch, "<br>----------- xxl-job job callback error, errorMsg:"+attempt.Err.Error())
			continue
		}
		lastRet = attempt.Ret
		lastErr = nil
		if attempt.Ret != nil && attempt.Ret.Code == 200 {
			s.logCallbackBatch(batch, "<br>----------- xxl-job job callback finish.")
			return
		}
		s.logCallbackBatch(batch, fmt.Sprintf("<br>----------- xxl-job job callback fail, callbackResult:%+v", attempt.Ret))
	}
	s.appendFailCallbackFile(batch)
	if lastErr != nil {
		s.logger.Warn("执行器回调 Admin 失败", "count", len(batch), "baseURL", lastBaseURL, "err", lastErr)
		return
	}
	if lastRet == nil {
		s.logger.Warn("执行器回调 Admin 返回空响应", "count", len(batch), "baseURL", lastBaseURL)
		return
	}
	s.logger.Warn("执行器回调 Admin 返回非成功", "count", len(batch), "baseURL", lastBaseURL, "code", lastRet.Code, "msg", lastRet.Msg)
}

func (s *Server) logCallbackBatch(batch []protocol.HandleCallbackParam, line string) {
	for _, item := range batch {
		logDateTime := item.LogDateTime
		if logDateTime <= 0 {
			logDateTime = item.LogDateTim
		}
		s.appendLog(logDateTime, item.LogID, line)
	}
}

func (s *Server) jobStateLocked(jobID, logID int64) *runningJob {
	if logID > 0 {
		if state := s.running[runningKey(jobID, logID)]; state != nil {
			return state
		}
	}
	if state := s.running[runningKey(jobID, 0)]; state != nil {
		return state
	}
	prefix := runningKeyPrefix(jobID)
	for key, state := range s.running {
		if state != nil && strings.HasPrefix(key, prefix) {
			return state
		}
	}
	return nil
}

func (s *Server) stopReason(state *runningJob) string {
	if state == nil {
		return executorKillReason
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return normalizeStopReason(state.stopReason)
}

func (s *Server) cancelJobStatesLocked(jobID int64, reason string) int {
	prefix := runningKeyPrefix(jobID)
	seen := map[*runningJob]struct{}{}
	s.clearQueuedJobLogIDsLocked(jobID)
	for key, state := range s.running {
		if state == nil || !strings.HasPrefix(key, prefix) {
			continue
		}
		if _, ok := seen[state]; !ok {
			state.stopReason = normalizeStopReason(reason)
			state.cancel()
			seen[state] = struct{}{}
		}
		delete(s.running, key)
	}
	if len(seen) > 0 {
		delete(s.idleJobThreads, jobID)
	}
	return len(seen)
}

func (s *Server) markIdleJobThreadLocked(jobID int64) {
	if jobID <= 0 {
		return
	}
	now := time.Now()
	s.cleanupIdleJobThreadsLocked(now)
	if s.idleJobThreads == nil {
		s.idleJobThreads = map[int64]time.Time{}
	}
	s.idleJobThreads[jobID] = now.Add(defaultExecutorIdleJobThreadRetention)
}

func (s *Server) consumeIdleJobThreadLocked(jobID int64) bool {
	if jobID <= 0 {
		return false
	}
	s.cleanupIdleJobThreadsLocked(time.Now())
	if _, ok := s.idleJobThreads[jobID]; !ok {
		return false
	}
	delete(s.idleJobThreads, jobID)
	return true
}

func (s *Server) cleanupIdleJobThreadsLocked(now time.Time) {
	for jobID, expiresAt := range s.idleJobThreads {
		if !expiresAt.After(now) {
			delete(s.idleJobThreads, jobID)
		}
	}
}

func (s *Server) stopRunningJobs(logger *slog.Logger) {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		grace := s.shutdownGracePeriod()
		running := s.runningJobSnapshot()
		if len(running) == 0 {
			return
		}
		if waitRunningJobs(running, grace) {
			return
		}
		cancelled := s.cancelAllRunningJobs(executorShutdownReason)
		if len(cancelled) == 0 {
			return
		}
		if !waitRunningJobs(cancelled, grace) {
			if logger == nil {
				logger = slog.Default()
			}
			logger.Warn("executor shutdown still has running jobs after cancel", "count", len(cancelled), "grace", grace.String())
		}
	})
}

func (s *Server) shutdownGracePeriod() time.Duration {
	if s == nil {
		return defaultExecutorShutdownGracePeriod
	}
	if s.cfg.ShutdownGracePeriod < 0 {
		return 0
	}
	if s.cfg.ShutdownGracePeriod == 0 {
		return defaultExecutorShutdownGracePeriod
	}
	return s.cfg.ShutdownGracePeriod
}

func (s *Server) runningJobSnapshot() []*runningJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[*runningJob]struct{}{}
	jobs := make([]*runningJob, 0, len(s.running))
	for _, state := range s.running {
		if state == nil {
			continue
		}
		if _, ok := seen[state]; ok {
			continue
		}
		seen[state] = struct{}{}
		jobs = append(jobs, state)
	}
	return jobs
}

func (s *Server) cancelAllRunningJobs(reason string) []*runningJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[*runningJob]struct{}{}
	jobs := make([]*runningJob, 0, len(s.running))
	for key := range s.queuedLogIDs {
		delete(s.queuedLogIDs, key)
	}
	for jobID := range s.idleJobThreads {
		delete(s.idleJobThreads, jobID)
	}
	for _, state := range s.running {
		if state == nil {
			continue
		}
		if _, ok := seen[state]; ok {
			continue
		}
		state.stopReason = normalizeStopReason(reason)
		state.cancel()
		seen[state] = struct{}{}
		jobs = append(jobs, state)
	}
	return jobs
}

func waitRunningJobs(jobs []*runningJob, timeout time.Duration) bool {
	if len(jobs) == 0 {
		return true
	}
	if allRunningJobsDone(jobs) {
		return true
	}
	if timeout <= 0 {
		return false
	}
	timer := time.NewTimer(timeout)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer timer.Stop()
	defer ticker.Stop()
	for {
		select {
		case <-timer.C:
			return allRunningJobsDone(jobs)
		case <-ticker.C:
			if allRunningJobsDone(jobs) {
				return true
			}
		}
	}
}

func allRunningJobsDone(jobs []*runningJob) bool {
	for _, job := range jobs {
		if job == nil {
			continue
		}
		select {
		case <-job.done:
		default:
			return false
		}
	}
	return true
}

func (s *Server) shouldFailOnce(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failOnce[key] {
		return false
	}
	s.failOnce[key] = true
	return true
}

func (s *Server) executeGlue(ctx context.Context, param protocol.TriggerParam, state *runningJob) (int, string) {
	runtime, ok := GlueRuntimeSpec(param.GlueType)
	if !ok {
		msg := fmt.Sprintf("unsupported GLUE type: %s", param.GlueType)
		s.appendLogParam(param, msg)
		return 500, msg
	}
	display := runtime.GlueType
	if !runtime.Script {
		msg := fmt.Sprintf("unsupported GLUE type: %s", param.GlueType)
		s.appendLogParam(param, msg)
		return 500, msg
	}
	scriptFile, writeErr := WriteGlueScriptFile(s.cfg.LogDir, param.JobID, param.GlueUpdatetime, param.GlueType, param.GlueSource)
	if writeErr != nil {
		msg := fmt.Sprintf("%s script file unavailable: %s", display, writeErr.Error())
		s.appendLogParam(param, msg)
		return 500, msg
	}
	s.appendLogParam(param, fmt.Sprintf("----------- script file:%s -----------", scriptFile))
	cmd, err := CommandForGlueScriptFile(ctx, runtime, scriptFile, GlueScriptParams(param.ExecutorParams, param.BroadcastIndex, param.BroadcastTotal), exec.LookPath)
	if err != nil {
		msg := "script exit value(-1) is failed"
		s.appendLogParam(param, fmt.Sprintf("%s runtime unavailable: %s", display, err.Error()))
		s.appendLogParam(param, msg)
		return 500, msg
	}
	exitValue, err := s.runGlueCommand(param, cmd)
	if ctx.Err() != nil {
		return s.interruptedExecutionResult(param, state, ctx)
	}
	if err != nil && exitValue < 0 {
		s.appendLogParam(param, err.Error())
	}
	if exitValue == 0 {
		return 200, ""
	}
	msg := fmt.Sprintf("script exit value(%d) is failed", exitValue)
	if err != nil {
		s.appendLogParam(param, msg)
	}
	return 500, msg
}

func (s *Server) executeGlueGroovy(ctx context.Context, param protocol.TriggerParam, state *runningJob) (int, string) {
	display := "GLUE_GROOVY"
	if strings.TrimSpace(param.GlueSource) == "" {
		msg := ">>>>>>>>>>> xxl-glue, loadNewInstance error, instance is null"
		s.appendLogParam(param, msg)
		return 500, msg
	}
	cmd, cleanup, err := CommandForGlueGroovyHandler(ctx, s.cfg.LogDir, GlueGroovyInvocation{
		JobID:          param.JobID,
		LogID:          param.LogID,
		LogDateTime:    param.LogDateTime,
		LogFileName:    s.logFileName(param),
		GlueUpdatetime: param.GlueUpdatetime,
		GlueSource:     param.GlueSource,
		ExecutorParams: param.ExecutorParams,
		BroadcastIndex: param.BroadcastIndex,
		BroadcastTotal: param.BroadcastTotal,
	}, exec.LookPath)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		msg := fmt.Sprintf("%s runtime unavailable: %s", display, err.Error())
		s.appendLogParam(param, msg)
		return 500, msg
	}
	output, err := cmd.CombinedOutput()
	logText, code, msg, ok := ParseGlueGroovyResult(string(output))
	if strings.TrimSpace(logText) != "" {
		s.appendLogParam(param, logText)
	}
	if ctx.Err() != nil {
		return s.interruptedExecutionResult(param, state, ctx)
	}
	if ok {
		code, msg = normalizeExecutorHandleResult(code, msg)
		if code == protocol.ReturnFailCode && msg == "job handle result lost." {
			s.appendLogParam(param, msg)
		}
		return code, msg
	}
	if err != nil {
		msg := fmt.Sprintf("%s failed: %s", display, err.Error())
		if strings.TrimSpace(logText) != "" {
			msg += ": " + strings.TrimSpace(logText)
		}
		s.appendLogParam(param, msg)
		return 500, msg
	}
	msg = fmt.Sprintf("%s executed", display)
	s.appendLogParam(param, msg)
	return 200, msg
}

func (s *Server) runGlueCommand(param protocol.TriggerParam, cmd *exec.Cmd) (int, error) {
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return -1, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return -1, err
	}
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go s.scanGlueOutput(param, stdout, &wg)
	go s.scanGlueOutput(param, stderr, &wg)
	waitErr := cmd.Wait()
	wg.Wait()
	if waitErr == nil {
		return 0, nil
	}
	if exitErr, ok := waitErr.(*exec.ExitError); ok {
		return exitErr.ExitCode(), waitErr
	}
	return -1, waitErr
}

func (s *Server) scanGlueOutput(param protocol.TriggerParam, reader io.Reader, wg *sync.WaitGroup) {
	defer wg.Done()
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		s.appendLogParam(param, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		s.appendLogParam(param, err.Error())
	}
}

func (s *Server) log(c *fiber.Ctx) error {
	var param protocol.LogParam
	if err := parseExecutorRequest(c, &param); err != nil {
		return c.JSON(executorRequestError(err))
	}
	logDateTime := param.LogDateTim
	if logDateTime <= 0 {
		logDateTime = param.LogDateTime
	}
	lines, ok := s.readLogLines(logDateTime, param.LogID)
	var window LogWindow
	if !ok {
		window = MissingLogWindow(param.FromLineNum, "readLog fail, logFile not exists")
	} else {
		window = LogWindowFromLines(lines, param.FromLineNum, false)
	}
	data := fiber.Map{
		"logContent":  window.LogContent,
		"fromLineNum": window.FromLineNum,
		"toLineNum":   window.ToLineNum,
		"isEnd":       window.IsEnd,
	}
	return c.JSON(fiber.Map{
		"code": 200,
		"msg":  "Success",
		"data": data,
	})
}

func (s *Server) appendLogParam(param protocol.TriggerParam, line string) {
	s.appendLog(param.LogDateTime, param.LogID, line)
}

func (s *Server) appendLog(logDateTime int64, logID int64, line string) {
	if logID <= 0 || s.logStore == nil {
		return
	}
	if err := s.logStore.Append(logDateTime, logID, line); err != nil {
		s.logger.Warn("执行器写入日志失败", "logId", logID, "err", err)
	}
}

func (s *Server) readLogLines(logDateTime int64, logID int64) ([]string, bool) {
	if s.logStore == nil {
		return nil, false
	}
	lines, ok, err := s.logStore.Read(logDateTime, logID)
	if err != nil {
		s.logger.Warn("执行器读取日志失败", "logId", logID, "err", err)
	}
	if !ok {
		return nil, false
	}
	return lines, true
}

func (s *Server) logFileName(param protocol.TriggerParam) string {
	if s != nil && s.logStore != nil {
		if namer, ok := s.logStore.(LogFileNamer); ok {
			return namer.LogFileName(param.LogDateTime, param.LogID)
		}
	}
	if s == nil {
		return ""
	}
	return LogFilePathWithDate(s.cfg.LogDir, param.LogID, param.LogDateTime)
}

// Addr returns the configured bind address.
func (s *Server) Addr() string {
	if s == nil {
		return ""
	}
	return s.cfg.Addr
}

// Listen starts the Fiber app and registry loop.
func (s *Server) Listen() error {
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return fmt.Errorf("failed to listen: %w", err)
	}
	defer ln.Close()
	s.setRegistryAddress(s.registryAddressForBoundAddress(ln.Addr()))

	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	defer func() {
		cancel()
		s.unregister(s.logger)
		s.stopRunningJobs(s.logger)
		s.stopCallbackWorker()
		s.handlers.Destroy(context.Background(), s.logger)
	}()
	s.handlers.Init(ctx, s.logger)
	s.startCallbackWorker()
	s.startRegistryLoopWithContext(ctx, s.logger)
	StartLogFileCleaner(ctx, s.cfg.LogDir, s.cfg.LogRetentionDays, s.logger)
	return s.app.Listener(ln)
}

// Shutdown stops the registry loop, unregisters the executor, and shuts down the app.
func (s *Server) Shutdown() error {
	if s.cancel != nil {
		s.cancel()
	}
	s.unregister(s.logger)
	err := s.app.Shutdown()
	s.stopRunningJobs(s.logger)
	s.stopCallbackWorker()
	s.handlers.Destroy(context.Background(), s.logger)
	return err
}

// StartRegistryLoop periodically registers the executor address with admin.
func (s *Server) StartRegistryLoop(ctx context.Context, logger *slog.Logger) {
	s.startRegistryLoopWithContext(ctx, logger)
}

func (s *Server) startRegistryLoop() {
	s.startRegistryLoopWithContext(context.Background(), s.logger)
}

func (s *Server) startRegistryLoopWithContext(ctx context.Context, logger *slog.Logger) {
	if strings.TrimSpace(s.cfg.AdminURL) == "" || strings.TrimSpace(s.cfg.AppName) == "" {
		return
	}
	address := s.currentRegistryAddress()
	New(Config{
		AdminURL:   s.cfg.AdminURL,
		Token:      s.cfg.Token,
		HTTPClient: s.cfg.RegistryHTTPClient,
	}).StartRegistryLoop(ctx, RegistryLoopConfig{
		AppName:    s.cfg.AppName,
		Address:    address,
		Interval:   s.cfg.RegistryInterval,
		Logger:     logger,
		HTTPClient: s.cfg.RegistryHTTPClient,
	})
}

func (s *Server) unregister(logger *slog.Logger) {
	if strings.TrimSpace(s.cfg.AdminURL) == "" || strings.TrimSpace(s.cfg.AppName) == "" {
		return
	}
	address := s.currentRegistryAddress()
	New(Config{
		AdminURL:   s.cfg.AdminURL,
		Token:      s.cfg.Token,
		HTTPClient: s.cfg.RegistryHTTPClient,
	}).Unregister(RegistryConfig{
		AppName:    s.cfg.AppName,
		Address:    address,
		Logger:     logger,
		HTTPClient: s.cfg.RegistryHTTPClient,
	})
}

func (s *Server) registryAddressForBoundAddress(boundAddr net.Addr) string {
	if s == nil {
		return ""
	}
	if address := normalizeRegistryAddress(s.cfg.RegistryAddress); address != "" {
		return address
	}
	return registryAddressForBind(s.cfg.Addr, boundAddr)
}

func (s *Server) setRegistryAddress(address string) {
	if s == nil {
		return
	}
	s.registryMu.Lock()
	defer s.registryMu.Unlock()
	s.registryAddress = address
}

func (s *Server) currentRegistryAddress() string {
	if s == nil {
		return ""
	}
	s.registryMu.RLock()
	address := s.registryAddress
	s.registryMu.RUnlock()
	if address != "" {
		return address
	}
	return s.registryAddressForBoundAddress(nil)
}

func (s *Server) auth(c *fiber.Ctx) error {
	if !s.validToken(c) {
		return c.JSON(fiber.Map{"code": 500, "msg": "The access token is wrong."})
	}
	return c.Next()
}

func (s *Server) rawURI(expected string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		uri := executorRequestURI(c)
		if uri != expected {
			return c.JSON(fiber.Map{"code": protocol.ReturnFailCode, "msg": fmt.Sprintf("invalid request, uri-mapping(%s) not found.", uri)})
		}
		return c.Next()
	}
}

func (s *Server) fallback(c *fiber.Ctx) error {
	if !strings.EqualFold(c.Method(), fiber.MethodPost) {
		return c.JSON(fiber.Map{"code": protocol.ReturnFailCode, "msg": "invalid request, HttpMethod not support."})
	}
	uri := executorRequestURI(c)
	if uri == "" {
		return c.JSON(fiber.Map{"code": protocol.ReturnFailCode, "msg": "invalid request, uri-mapping empty."})
	}
	if !s.validToken(c) {
		return c.JSON(fiber.Map{"code": protocol.ReturnFailCode, "msg": "The access token is wrong."})
	}
	return c.JSON(fiber.Map{"code": protocol.ReturnFailCode, "msg": fmt.Sprintf("invalid request, uri-mapping(%s) not found.", uri)})
}

func executorRequestURI(c *fiber.Ctx) string {
	uri := strings.TrimSpace(c.OriginalURL())
	if uri != "" {
		return uri
	}
	return strings.TrimSpace(c.Path())
}

func (s *Server) validToken(c *fiber.Ctx) bool {
	token := c.Get(protocol.ExecutorAccessTokenHeader)
	if token == "" {
		token = c.Get(protocol.ExecutorAccessTokenAltHeader)
	}
	return s.cfg.Token == "" || token == s.cfg.Token
}
