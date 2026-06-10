package router

import (
	"bufio"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/qingfang/go-job/backend/internal/auth"
	"github.com/qingfang/go-job/backend/internal/config"
	"github.com/qingfang/go-job/backend/internal/model"
	"github.com/qingfang/go-job/backend/internal/scheduler"
	"github.com/qingfang/go-job/backend/internal/service"
	"github.com/qingfang/go-job/backend/internal/trigger"
	executorclient "github.com/qingfang/go-job/backend/pkg/client"
	"github.com/qingfang/go-job/backend/pkg/protocol"
)

type Handler struct {
	cfg               config.Config
	repo              *service.Repository
	triggerDispatcher *trigger.Dispatcher
	registries        *registryProcessor
	callbacks         *callbackProcessor
}

type registryWork struct {
	remove        bool
	registryGroup string
	registryKey   string
	registryValue string
}

type registryProcessor struct {
	queue chan registryWork
	once  sync.Once
	h     *Handler
	mu    sync.Mutex
	count int
}

type callbackProcessor struct {
	queue chan []protocol.HandleCallbackParam
	once  sync.Once
	h     *Handler
	mu    sync.Mutex
	count int
}

const (
	registryCoreWorkerCount       = 2
	registryMaxWorkerCount        = 10
	registryQueueCapacity         = 2000
	registryExtraWorkerIdleWindow = 30 * time.Second

	callbackCoreWorkerCount       = 2
	callbackMaxWorkerCount        = 20
	callbackQueueCapacity         = 3000
	callbackExtraWorkerIdleWindow = 30 * time.Second
)

func newRegistryProcessor(h *Handler) *registryProcessor {
	p := &registryProcessor{
		queue: make(chan registryWork, registryQueueCapacity),
		h:     h,
	}
	p.once.Do(func() {
		for i := 0; i < registryCoreWorkerCount; i++ {
			p.startWorker(false, nil)
		}
	})
	return p
}

func newCallbackProcessor(h *Handler) *callbackProcessor {
	p := &callbackProcessor{
		queue: make(chan []protocol.HandleCallbackParam, callbackQueueCapacity),
		h:     h,
	}
	p.once.Do(func() {
		for i := 0; i < callbackCoreWorkerCount; i++ {
			p.startWorker(false, nil)
		}
	})
	return p
}

type rollingLogChunk struct {
	FromLineNum int    `json:"fromLineNum"`
	ToLineNum   int    `json:"toLineNum"`
	Content     string `json:"content"`
	End         bool   `json:"end"`
}

const scheduleStartPreRead = 5 * time.Second

var errInvalidLogin = errors.New("invalid login")
var errLoginParamEmpty = errors.New("login param empty")

func New(app *fiber.App, cfg config.Config, repo *service.Repository, dispatchers ...*trigger.Dispatcher) {
	dispatcher := trigger.NewDispatcher(cfg, repo)
	if len(dispatchers) > 0 && dispatchers[0] != nil {
		dispatcher = dispatchers[0]
	}
	h := Handler{cfg: cfg, repo: repo, triggerDispatcher: dispatcher}
	h.registries = newRegistryProcessor(&h)
	h.callbacks = newCallbackProcessor(&h)
	app.Use(h.handleRepositoryErrors)
	app.Get("/healthz", h.health)
	app.Get("/readyz", h.ready)
	app.Post("/api/auth/login", h.login)
	app.Post("/api/auth/logout", h.requireAuth, h.logout)
	app.Get("/auth/login", h.legacyLoginPage)
	app.Post("/auth/doLogin", h.legacyLogin)
	app.Post("/auth/logout", h.legacyLogout)
	app.All("/auth/updatePwd", h.requireAuth, h.updatePasswordByRequest)
	app.All("/errorpage", legacyPageEntry("/403", "错误页已迁移到现代前端"))

	executor := app.Group("/api/executor")
	executor.Post("/registry", h.registry)
	executor.Post("/registryRemove", h.registryRemove)
	executor.Post("/callback", h.callback)
	executor.Post("/beat", h.beat)

	app.All("/api/registry", h.registry)
	app.All("/api/registryRemove", h.registryRemove)
	app.All("/api/callback", h.callback)
	app.All("/api/:uri", h.adminBizOpenAPIGateway)

	api := app.Group("/api", h.requireAuth)
	api.Get("/me", h.me)
	api.Get("/system-config", h.requireAdmin, h.systemConfig)
	api.Post("/system-config", h.requireAdmin, h.saveSystemConfig)
	api.Get("/users", h.requireAdmin, h.users)
	api.Get("/users/:id", h.requireAdmin, h.userByID)
	api.Post("/users", h.requireAdmin, h.saveUser)
	api.Delete("/users/:id", h.requireAdmin, h.deleteUser)
	api.Post("/profile/password", h.changePassword)
	api.Get("/job-groups", h.groups)
	api.Get("/job-groups/:id", h.groupByID)
	api.Post("/job-groups", h.requireAdmin, h.saveGroup)
	api.Delete("/job-groups/:id", h.requireAdmin, h.deleteGroup)
	api.Get("/jobs", h.jobs)
	api.Get("/jobs/next-trigger-times", h.nextTriggerTime)
	api.Get("/jobs/:id", h.jobByID)
	api.Post("/jobs", h.saveJob)
	api.Delete("/jobs/:id", h.deleteJob)
	api.Get("/jobs/:id/glue", h.getGlue)
	api.Get("/jobs/:id/glue/history", h.listGlue)
	api.Post("/jobs/:id/glue", h.saveGlue)
	api.Post("/jobs/:id/start", h.startJob)
	api.Post("/jobs/:id/stop", h.stopJob)
	api.Post("/jobs/:id/trigger", h.triggerJob)
	api.Get("/logs", h.logs)
	api.Post("/logs/clear", h.clearLog)
	api.Get("/logs/:id", h.logDetail)
	api.Post("/logs/:id/kill", h.killLogByRequestID)
	api.Get("/logs/:id/rolling", h.rollingLog)
	api.Get("/logs/:id/stream", h.streamLog)
	api.Get("/reports", h.reports)
	api.Get("/alerts", h.requireAdmin, h.alerts)
	api.Post("/alerts/mock", h.requireAdmin, h.mockAlert)
	api.Post("/alerts/test", h.requireAdmin, h.testAlert)

	legacy := app.Group("", h.requireAuth)
	legacy.Get("/", h.legacyDashboard)
	legacy.Get("/dashboard", h.legacyDashboard)
	legacy.Get("/help", legacyPageEntry("/", "帮助页已迁移到项目文档"))
	legacy.All("/chartInfo", h.chartInfo)
	legacy.Get("/jobgroup", h.requireAdmin, legacyPageEntry("/job-groups", "执行器管理页已迁移到现代前端"))
	legacy.All("/jobgroup/pageList", h.requireAdmin, h.groups)
	legacy.All("/jobgroup/loadById", h.loadGroupByRequestID)
	legacy.All("/jobgroup/insert", h.requireAdmin, h.saveGroup)
	legacy.All("/jobgroup/save", h.requireAdmin, h.saveGroup)
	legacy.All("/jobgroup/update", h.requireAdmin, h.saveGroup)
	legacy.All("/jobgroup/delete", h.requireAdmin, h.deleteGroupByRequestID)
	legacy.All("/jobgroup/remove", h.requireAdmin, h.deleteGroupByRequestID)
	legacy.Get("/jobinfo", legacyPageEntry("/jobs", "任务管理页已迁移到现代前端"))
	legacy.All("/jobinfo/pageList", h.jobs)
	legacy.All("/jobinfo/insert", h.saveJob)
	legacy.All("/jobinfo/add", h.saveJob)
	legacy.All("/jobinfo/update", h.saveJob)
	legacy.All("/jobinfo/delete", h.deleteJobByRequestID)
	legacy.All("/jobinfo/remove", h.deleteJobByRequestID)
	legacy.All("/jobinfo/start", h.startJobByRequestID)
	legacy.All("/jobinfo/stop", h.stopJobByRequestID)
	legacy.All("/jobinfo/trigger", h.triggerJobByRequestID)
	legacy.All("/jobinfo/nextTriggerTime", h.nextTriggerTime)
	legacy.Get("/joblog", legacyPageEntry("/logs", "调度日志页已迁移到现代前端"))
	legacy.All("/joblog/pageList", h.logs)
	legacy.All("/joblog/logDetailPage", h.logDetailPageByRequestID)
	legacy.All("/joblog/logDetailCat", h.rollingLogByRequestID)
	legacy.All("/joblog/logKill", h.killLogByRequestID)
	legacy.All("/joblog/clearLog", h.clearLog)
	legacy.Get("/user", h.requireAdmin, legacyPageEntry("/users", "用户管理页已迁移到现代前端"))
	legacy.All("/user/pageList", h.requireAdmin, h.users)
	legacy.All("/user/loadById", h.requireAdmin, h.loadUserByRequestID)
	legacy.All("/user/insert", h.requireAdmin, h.saveUser)
	legacy.All("/user/add", h.requireAdmin, h.saveUser)
	legacy.All("/user/update", h.requireAdmin, h.saveUser)
	legacy.All("/user/delete", h.requireAdmin, h.deleteUserByRequestID)
	legacy.All("/user/remove", h.requireAdmin, h.deleteUserByRequestID)
	legacy.All("/user/updatePwd", h.updatePasswordByRequest)
	legacy.All("/jobcode", h.getGlueByRequestID)
	legacy.All("/jobcode/save", h.saveGlueByRequestID)
}

func legacyPageEntry(modernPath string, summary string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		content := fiber.Map{"path": modernPath, "summary": summary}
		if strings.Contains(strings.ToLower(c.Get("Accept")), "application/json") || strings.EqualFold(c.Get("X-Requested-With"), "XMLHttpRequest") {
			return c.JSON(fiber.Map{"code": 200, "data": content, "content": content, "msg": summary})
		}
		return c.Redirect(modernPath, fiber.StatusFound)
	}
}

func (h Handler) legacyLoginPage(c *fiber.Ctx) error {
	modernPath := "/login"
	summary := "登录页已迁移到现代前端"
	if h.requestHasValidAuth(c) {
		modernPath = "/"
		summary = "已登录，跳转首页"
	}
	return legacyPageEntry(modernPath, summary)(c)
}

func (h Handler) legacyDashboard(c *fiber.Ctx) error {
	counts, err := h.repo.DashboardCounts()
	if err != nil {
		return err
	}
	content := fiber.Map{
		"jobInfoCount":       counts.JobInfoCount,
		"jobLogCount":        counts.JobLogCount,
		"jobLogSuccessCount": counts.JobLogSuccessCount,
		"executorCount":      counts.ExecutorCount,
	}
	return c.JSON(fiber.Map{"code": 200, "data": content, "content": content, "msg": "Success"})
}

func (h Handler) handleRepositoryErrors(c *fiber.Ctx) error {
	if err := c.Next(); err != nil {
		if err == sql.ErrNoRows {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"code": 404, "msg": "资源不存在"})
		}
		return err
	}
	return nil
}

func (h Handler) health(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"code": 200, "data": "ok"})
}

func (h Handler) ready(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"code": 200, "data": "ready"})
}

func (h Handler) login(c *fiber.Ctx) error {
	user, _, reqErr, authErr := h.authenticateLoginRequest(c)
	if reqErr != nil {
		if errors.Is(reqErr, errLoginParamEmpty) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"code": 400, "msg": "用户名和密码必填"})
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"code": 400, "msg": reqErr.Error()})
	}
	if authErr != nil {
		if !errors.Is(authErr, errInvalidLogin) {
			return authErr
		}
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"code": 401, "msg": "用户名或密码错误"})
	}
	return h.loginSuccess(c, *user, false, false)
}

func (h Handler) legacyLogin(c *fiber.Ctx) error {
	user, remember, reqErr, authErr := h.authenticateLoginRequest(c)
	if reqErr != nil {
		if errors.Is(reqErr, errLoginParamEmpty) {
			return legacyAuthResponse(c, protocol.ReturnFailCode, "账号或密码为空")
		}
		return legacyAuthResponse(c, protocol.ReturnFailCode, reqErr.Error())
	}
	if authErr != nil {
		if !errors.Is(authErr, errInvalidLogin) {
			return authErr
		}
		return legacyAuthResponse(c, protocol.ReturnFailCode, "账号或密码错误")
	}
	return h.loginSuccess(c, *user, true, remember)
}

func (h Handler) authenticateLoginRequest(c *fiber.Ctx) (*model.User, bool, error, error) {
	var req struct {
		Username   string `json:"username" form:"username"`
		UserName   string `json:"userName" form:"userName"`
		Password   string `json:"password" form:"password"`
		IfRemember string `json:"ifRemember" form:"ifRemember"`
	}
	if err := c.BodyParser(&req); err != nil {
		return nil, false, fmt.Errorf("请求格式错误"), nil
	}
	setStringFromRequest(c, &req.Username, "username")
	setStringFromRequest(c, &req.UserName, "userName")
	setRawStringFromRequest(c, &req.Password, "password")
	setStringFromRequest(c, &req.IfRemember, "ifRemember")
	if req.Username == "" {
		req.Username = req.UserName
	}
	if strings.TrimSpace(req.Username) == "" || strings.TrimSpace(req.Password) == "" {
		return nil, false, errLoginParamEmpty, nil
	}
	user, err := h.repo.FindUser(req.Username)
	if err == sql.ErrNoRows || (err == nil && !auth.VerifyPassword(user.Password, req.Password)) {
		return nil, false, nil, errInvalidLogin
	}
	if err != nil {
		return nil, false, nil, err
	}
	remember := strings.EqualFold(strings.TrimSpace(req.IfRemember), "on")
	return user, remember, nil, nil
}

func (h Handler) loginSuccess(c *fiber.Ctx, user model.User, legacy bool, remember bool) error {
	tokenTTL := auth.DefaultTokenTTL
	token, err := auth.IssueTokenWithTTL(user, h.cfg.Security.JWTSecret, tokenTTL)
	if err != nil {
		return err
	}
	cookie := &fiber.Cookie{Name: "go_job_token", Value: token, Path: "/", HTTPOnly: true, SameSite: "Lax"}
	if legacy {
		signature, err := auth.NewLegacySignature()
		if err != nil {
			return err
		}
		legacyToken, err := auth.IssueLegacyToken(user.ID, signature)
		if err != nil {
			return err
		}
		if err := h.repo.UpdateUserToken(user.ID, signature); err != nil {
			return err
		}
		c.Cookie(cookie)
		legacyCookie := &fiber.Cookie{Name: auth.LegacyCookieName, Value: legacyToken, Path: "/", HTTPOnly: true}
		if remember {
			legacyCookie.MaxAge = auth.LegacyRememberCookieMaxAge
		}
		c.Cookie(legacyCookie)
		return legacyAuthResponse(c, protocol.ReturnSuccessCode, "Success")
	}
	c.Cookie(cookie)
	claims, err := auth.ParseToken(token, h.cfg.Security.JWTSecret)
	if err != nil {
		return err
	}
	data := fiber.Map{"token": token, "csrfToken": claims.CSRFToken, "user": user}
	return c.JSON(fiber.Map{"code": 200, "data": data})
}

func (h Handler) logout(c *fiber.Ctx) error {
	clearModernAuthCookie(c)
	summary := "已退出登录"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{
		"success": true,
		"summary": summary,
	}, "content": summary, "msg": summary})
}

func (h Handler) legacyLogout(c *fiber.Ctx) error {
	code := protocol.ReturnSuccessCode
	msg := "Success"
	if token := strings.TrimSpace(c.Cookies(auth.LegacyCookieName)); token != "" {
		userID, _, err := auth.ParseLegacyToken(token)
		if err != nil {
			code = protocol.ReturnFailCode
			msg = "token is invalid"
		} else if err := h.repo.UpdateUserToken(userID, ""); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				code = protocol.ReturnFailCode
				msg = "token remove fail"
			} else {
				return err
			}
		}
	}
	clearLegacyAuthCookie(c)
	clearModernAuthCookie(c)
	return legacyAuthResponse(c, code, msg)
}

func clearModernAuthCookie(c *fiber.Ctx) {
	c.Cookie(&fiber.Cookie{Name: "go_job_token", Value: "", Path: "/", MaxAge: -1, Expires: time.Unix(0, 0), HTTPOnly: true, SameSite: "Lax"})
}

func clearLegacyAuthCookie(c *fiber.Ctx) {
	c.Cookie(&fiber.Cookie{Name: auth.LegacyCookieName, Value: "", Path: "/", MaxAge: -1, Expires: time.Unix(0, 0), HTTPOnly: true})
}

func (h Handler) requestHasValidAuth(c *fiber.Ctx) bool {
	if token := authTokenFromRequest(c); token != "" {
		if _, err := auth.ParseToken(token, h.cfg.Security.JWTSecret); err == nil {
			return true
		}
	}
	_, err := h.legacyAuthClaimsFromRequest(c)
	return err == nil
}

func legacyAuthResponse(c *fiber.Ctx, code int, msg string) error {
	return c.JSON(fiber.Map{"code": code, "msg": msg, "data": nil})
}

func (h Handler) me(c *fiber.Ctx) error {
	claims := c.Locals("claims").(*auth.Claims)
	user, err := h.repo.FindUser(claims.Username)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{
		"username":   claims.Username,
		"role":       claims.Role,
		"permission": claims.Permission,
		"csrfToken":  claims.CSRFToken,
		"createdAt":  user.CreatedAt,
		"updatedAt":  user.UpdatedAt,
	}})
}

func (h Handler) systemConfig(c *fiber.Ctx) error {
	rows, err := h.repo.ListSystemConfigs()
	if err != nil {
		return err
	}
	configs := []fiber.Map{
		{"key": "executor.token", "value": h.cfg.Executor.Token, "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "executor.registryTTLSeconds", "value": strconv.Itoa(h.cfg.Executor.RegistryTTLSeconds), "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "executor.controlRequestTimeoutSeconds", "value": strconv.Itoa(h.cfg.Executor.ControlRequestTimeoutSeconds), "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "scheduler.enabled", "value": strconv.FormatBool(h.cfg.Scheduler.Enabled), "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "scheduler.maxConcurrentTriggers", "value": strconv.Itoa(h.cfg.Scheduler.MaxConcurrentTriggers), "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "scheduler.triggerPoolFastMax", "value": strconv.Itoa(h.cfg.Scheduler.FastTriggerConcurrency()), "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "scheduler.triggerPoolSlowMax", "value": strconv.Itoa(h.cfg.Scheduler.SlowTriggerConcurrency()), "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "scheduler.logRetentionDays", "value": strconv.Itoa(h.cfg.Scheduler.EffectiveLogRetentionDays()), "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "alert.webhookURL", "value": h.cfg.Alert.WebhookURL, "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "alert.dingTalkWebhookURL", "value": h.cfg.Alert.DingTalkWebhookURL, "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "alert.wecomWebhookURL", "value": h.cfg.Alert.WeComWebhookURL, "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "alert.smtpHost", "value": h.cfg.Alert.SMTPHost, "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "alert.smtpPort", "value": strconv.Itoa(h.cfg.Alert.SMTPPort), "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "alert.smtpUsername", "value": h.cfg.Alert.SMTPUsername, "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "alert.smtpFrom", "value": h.cfg.Alert.SMTPFrom, "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "alert.retryCount", "value": strconv.Itoa(h.cfg.Alert.RetryCount), "source": "runtime", "createdAt": nil, "updatedAt": nil},
	}
	for _, row := range rows {
		configs = append(configs, fiber.Map{
			"key": row.Key, "value": row.Value, "source": "database", "createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt,
		})
	}
	return c.JSON(fiber.Map{"code": 200, "data": configs})
}

func (h Handler) saveSystemConfig(c *fiber.Ctx) error {
	var req struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	req.Key = strings.TrimSpace(req.Key)
	switch req.Key {
	case "executor.token", "executor.registryTTLSeconds", "executor.controlRequestTimeoutSeconds", "scheduler.enabled", "scheduler.maxConcurrentTriggers", "scheduler.triggerPoolFastMax", "scheduler.triggerPoolSlowMax", "scheduler.logRetentionDays",
		"alert.webhookURL", "alert.dingTalkWebhookURL", "alert.wecomWebhookURL", "alert.smtpHost", "alert.smtpPort", "alert.smtpUsername", "alert.smtpFrom", "alert.retryCount":
	default:
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "不支持的系统配置项"})
	}
	if err := h.repo.UpsertSystemConfig(req.Key, req.Value); err != nil {
		return err
	}
	summary := "系统配置已保存，重启服务后生效"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{
		"success": true,
		"key":     req.Key,
		"summary": summary,
	}, "msg": summary, "content": summary})
}

func (h Handler) users(c *fiber.Ctx) error {
	rows, err := h.repo.ListUsers()
	if err != nil {
		return err
	}
	rows = filterUsers(rows, parseUserListFilter(c))
	if c.Path() == "/user/pageList" {
		sort.SliceStable(rows, func(i, j int) bool {
			return rows[i].Username < rows[j].Username
		})
		total := len(rows)
		return c.JSON(dataTablesPage(legacyUsers(rows), parsePageBounds(c, total), total))
	}
	return c.JSON(fiber.Map{"code": 200, "data": rows})
}

type legacyUser struct {
	ID         int64   `json:"id"`
	Username   string  `json:"username"`
	Password   *string `json:"password"`
	Token      string  `json:"token"`
	Role       int     `json:"role"`
	Permission string  `json:"permission"`
}

func legacyUsers(rows []model.User) []legacyUser {
	legacyRows := make([]legacyUser, 0, len(rows))
	for _, row := range rows {
		legacyRows = append(legacyRows, legacyUserRow(row))
	}
	return legacyRows
}

func legacyUserRow(row model.User) legacyUser {
	return legacyUser{
		ID:         row.ID,
		Username:   row.Username,
		Password:   nil,
		Token:      row.Token,
		Role:       row.Role,
		Permission: row.Permission,
	}
}

type userListFilter struct {
	Username string
	Role     *int
}

func parseUserListFilter(c *fiber.Ctx) userListFilter {
	filter := userListFilter{
		Username: requestString(c, "username"),
	}
	if role, err := strconv.Atoi(firstRequestValue(c, "role")); err == nil && role >= 0 {
		filter.Role = &role
	}
	return filter
}

func filterUsers(rows []model.User, filter userListFilter) []model.User {
	filtered := rows[:0]
	for _, row := range rows {
		if filter.Role != nil && row.Role != *filter.Role {
			continue
		}
		if !containsFold(row.Username, filter.Username) {
			continue
		}
		filtered = append(filtered, row)
	}
	return filtered
}

func (h Handler) userByID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	user, err := h.repo.GetUser(id)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": user})
}

func (h Handler) loadUserByRequestID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	user, err := h.repo.GetUser(id)
	if err != nil {
		return err
	}
	legacyRow := legacyUserRow(*user)
	return c.JSON(fiber.Map{"code": 200, "data": legacyRow, "content": legacyRow})
}

func (h Handler) saveUser(c *fiber.Ctx) error {
	legacy := isLegacyUserWritePath(c)
	var req struct {
		model.User
		Password string `json:"password"`
	}
	if len(c.Body()) > 0 || !legacy {
		if err := c.BodyParser(&req); err != nil {
			if legacy {
				return legacyReturnFail(c, "请求格式错误")
			}
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
		}
	}
	if legacy {
		applyLegacyUserRequest(c, &req.User, &req.Password)
	}
	if c.Path() == "/user/update" {
		return h.updateLegacyUser(c, &req.User, strings.TrimSpace(req.Password))
	}
	if c.Path() == "/user/insert" || c.Path() == "/user/add" {
		req.ID = 0
	}
	if err := h.validateAndNormalizeUser(c, &req.User, &req.Password); err != nil {
		if legacy {
			return legacyReturnFail(c, legacyUserSaveErrorMessage(err))
		}
		if err == service.ErrUserNameExists {
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "用户名已存在"})
		}
		if err == service.ErrUpdateCurrentUser {
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "不能修改当前登录用户"})
		}
		if err == sql.ErrNoRows {
			return err
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": err.Error()})
	}
	summary := "用户已更新"
	if req.ID == 0 {
		summary = "用户已创建"
	}
	var err error
	if legacy {
		err = h.repo.SaveUserLegacy(&req.User, req.Password)
	} else {
		err = h.repo.SaveUser(&req.User, req.Password)
	}
	if err != nil {
		if legacy {
			return legacyReturnFail(c, legacyUserSaveErrorMessage(err))
		}
		return err
	}
	if legacy {
		return legacyReturnSuccess(c, nil)
	}
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "id": req.ID, "username": req.Username, "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) updateLegacyUser(c *fiber.Ctx, user *model.User, password string) error {
	claims := c.Locals("claims").(*auth.Claims)
	if strings.TrimSpace(user.Username) == claims.Username {
		return legacyReturnFail(c, "禁止操作当前登录账号")
	}
	password = strings.TrimSpace(password)
	if password != "" && (len(password) < 4 || len(password) > 20) {
		return legacyReturnFail(c, "长度限制[4-20]")
	}
	user.Permission = strings.TrimSpace(user.Permission)
	if err := h.repo.UpdateUserLegacy(user, password); err != nil {
		if err == sql.ErrNoRows {
			return legacyReturnSuccess(c, nil)
		}
		return err
	}
	return legacyReturnSuccess(c, nil)
}

func (h Handler) validateAndNormalizeUser(c *fiber.Ctx, user *model.User, password *string) error {
	user.Username = strings.TrimSpace(user.Username)
	*password = strings.TrimSpace(*password)
	if user.Username == "" {
		return fmt.Errorf("用户名必填")
	}
	if len(user.Username) < 4 || len(user.Username) > 20 {
		return fmt.Errorf("用户名长度需在 4 到 20 位之间")
	}
	if user.ID == 0 {
		if *password == "" {
			return fmt.Errorf("新增用户必须设置密码")
		}
		if len(*password) < 4 || len(*password) > 20 {
			return fmt.Errorf("密码长度需在 4 到 20 位之间")
		}
		return h.repo.ValidateUserNameAvailable(user.ID, user.Username)
	}
	existing, err := h.repo.GetUser(user.ID)
	if err != nil {
		return err
	}
	claims := c.Locals("claims").(*auth.Claims)
	if existing.Username == claims.Username {
		return service.ErrUpdateCurrentUser
	}
	if *password != "" && (len(*password) < 4 || len(*password) > 20) {
		return fmt.Errorf("密码长度需在 4 到 20 位之间")
	}
	return h.repo.ValidateUserNameAvailable(user.ID, user.Username)
}

func (h Handler) deleteUser(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	return h.deleteUserID(c, id)
}

func (h Handler) deleteUserByRequestID(c *fiber.Ctx) error {
	id, err := requestSingleInt64(c, "id", "ids[]", "ids")
	if err != nil {
		return legacyReturnFail(c, "请选择一条数据")
	}
	return h.deleteUserID(c, id)
}

func (h Handler) deleteUserID(c *fiber.Ctx, id int64) error {
	claims := c.Locals("claims").(*auth.Claims)
	if err := h.repo.DeleteUser(id, claims.Username); err != nil {
		if err == service.ErrDeleteCurrentUser {
			if isLegacyUserWritePath(c) {
				return legacyReturnFail(c, "禁止操作当前登录账号")
			}
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "不能删除当前登录用户"})
		}
		if isLegacyUserWritePath(c) && err == sql.ErrNoRows {
			return legacyReturnSuccess(c, nil)
		}
		return err
	}
	if isLegacyUserWritePath(c) {
		return legacyReturnSuccess(c, nil)
	}
	summary := "用户已删除"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "id": id, "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) changePassword(c *fiber.Ctx) error {
	var req struct {
		Password string `json:"password"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	if len(req.Password) < 8 {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "密码长度至少 8 位"})
	}
	claims := c.Locals("claims").(*auth.Claims)
	if err := h.repo.ChangePassword(claims.Username, req.Password); err != nil {
		return err
	}
	summary := "密码已更新"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "username": claims.Username, "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) updatePasswordByRequest(c *fiber.Ctx) error {
	legacy := isLegacyPasswordPath(c)
	var req struct {
		OldPassword string `json:"oldPassword" form:"oldPassword"`
		Password    string `json:"password" form:"password"`
	}
	if len(c.Body()) > 0 || !legacy {
		if err := c.BodyParser(&req); err != nil {
			if legacy {
				return legacyReturnFail(c, "请求格式错误")
			}
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
		}
	}
	if legacy {
		setRawStringFromRequest(c, &req.OldPassword, "oldPassword")
		setStringFromRequest(c, &req.Password, "password")
	}
	oldPasswordRaw := req.OldPassword
	oldPassword := strings.TrimSpace(oldPasswordRaw)
	password := strings.TrimSpace(req.Password)
	if oldPassword == "" {
		if legacy {
			return legacyReturnFail(c, "请输入旧密码")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "旧密码必填"})
	}
	if password == "" {
		if legacy {
			return legacyReturnFail(c, "请输入旧密码")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "新密码必填"})
	}
	if len(password) < 4 || len(password) > 20 {
		if legacy {
			return legacyReturnFail(c, "长度限制[4-20]")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "密码长度需在 4 到 20 位之间"})
	}
	claims := c.Locals("claims").(*auth.Claims)
	user, err := h.repo.FindUser(claims.Username)
	if err != nil {
		return err
	}
	oldPasswordForVerify := oldPassword
	if legacy {
		oldPasswordForVerify = oldPasswordRaw
	}
	if !auth.VerifyPassword(user.Password, oldPasswordForVerify) {
		if legacy {
			return legacyReturnFail(c, "旧密码非法")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "旧密码无效"})
	}
	var writeErr error
	if legacy {
		writeErr = h.repo.ChangePasswordLegacy(claims.Username, password)
	} else {
		writeErr = h.repo.ChangePassword(claims.Username, password)
	}
	if writeErr != nil {
		return writeErr
	}
	if legacy {
		return legacyReturnSuccess(c, nil)
	}
	summary := "密码已更新"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "username": claims.Username, "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) groups(c *fiber.Ctx) error {
	legacy := c.Path() == "/jobgroup/pageList"
	var rows []model.JobGroup
	var err error
	if legacy {
		rows, err = h.repo.ListGroupsStored()
	} else {
		rows, err = h.repo.ListGroups()
	}
	if err != nil {
		return err
	}
	claims := c.Locals("claims").(*auth.Claims)
	if claims.Role != 1 {
		allowed := permissionSet(claims.Permission)
		filtered := rows[:0]
		for _, row := range rows {
			if allowed[row.ID] {
				filtered = append(filtered, row)
			}
		}
		rows = filtered
	}
	rows = filterGroups(rows, parseGroupListFilter(c))
	if legacy {
		total := len(rows)
		return c.JSON(dataTablesPage(legacyJobGroups(rows), parsePageBounds(c, total), total))
	}
	return c.JSON(fiber.Map{"code": 200, "data": rows})
}

type groupListFilter struct {
	AppName string
	Title   string
}

func parseGroupListFilter(c *fiber.Ctx) groupListFilter {
	return groupListFilter{
		AppName: requestString(c, "appname", "appName"),
		Title:   requestString(c, "title"),
	}
}

func filterGroups(rows []model.JobGroup, filter groupListFilter) []model.JobGroup {
	filtered := rows[:0]
	for _, row := range rows {
		if !containsFold(row.AppName, filter.AppName) || !containsFold(row.Title, filter.Title) {
			continue
		}
		filtered = append(filtered, row)
	}
	return filtered
}

func legacyJobGroups(rows []model.JobGroup) []fiber.Map {
	result := make([]fiber.Map, 0, len(rows))
	for _, row := range rows {
		result = append(result, legacyJobGroup(row))
	}
	return result
}

func legacyJobGroup(row model.JobGroup) fiber.Map {
	return fiber.Map{
		"id":           row.ID,
		"appname":      row.AppName,
		"title":        row.Title,
		"addressType":  row.AddressType,
		"addressList":  row.AddressList,
		"updateTime":   row.UpdatedAt,
		"registryList": splitLegacyAddressList(row.AddressList),
	}
}

func splitLegacyAddressList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if item := strings.TrimSpace(part); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func (h Handler) saveGroup(c *fiber.Ctx) error {
	legacy := isLegacyJobGroupWritePath(c)
	var group model.JobGroup
	if len(c.Body()) > 0 || !legacy {
		if err := c.BodyParser(&group); err != nil {
			if legacy {
				return legacyReturnFail(c, "请求格式错误")
			}
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
		}
	}
	if legacy {
		applyLegacyJobGroupRequest(c, &group)
	}
	if err := validateAndNormalizeGroupForPath(&group, c.Path()); err != nil {
		if legacy {
			return legacyReturnFail(c, err.Error())
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": err.Error()})
	}
	if legacy {
		switch c.Path() {
		case "/jobgroup/insert", "/jobgroup/save":
			group.ID = 0
		case "/jobgroup/update":
			if group.ID <= 0 {
				return legacyReturnFail(c, "")
			}
			if group.AddressType == 0 {
				addressList, err := h.repo.ActiveRegistryAddressList(group.AppName)
				if err != nil {
					return err
				}
				group.AddressList = addressList
			}
		}
	}
	summary := "执行器已更新"
	if group.ID == 0 {
		summary = "执行器已创建"
	}
	if err := h.repo.UpsertGroup(&group); err != nil {
		if legacy && errors.Is(err, sql.ErrNoRows) {
			return legacyReturnFail(c, "")
		}
		return err
	}
	if legacy {
		return legacyReturnSuccess(c, nil)
	}
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "id": group.ID, "appName": group.AppName, "title": group.Title, "summary": summary}, "content": summary, "msg": summary})
}

func isLegacyJobGroupWritePath(c *fiber.Ctx) bool {
	switch c.Path() {
	case "/jobgroup/insert", "/jobgroup/save", "/jobgroup/update":
		return true
	default:
		return false
	}
}

type groupValidationMode int

const (
	groupValidationModern groupValidationMode = iota
	groupValidationLegacyInsert
	groupValidationLegacyUpdate
)

func validateAndNormalizeGroupForPath(group *model.JobGroup, path string) error {
	switch path {
	case "/jobgroup/insert", "/jobgroup/save":
		return validateAndNormalizeGroup(group, groupValidationLegacyInsert)
	case "/jobgroup/update":
		return validateAndNormalizeGroup(group, groupValidationLegacyUpdate)
	default:
		return validateAndNormalizeGroup(group, groupValidationModern)
	}
}

func validateAndNormalizeGroup(group *model.JobGroup, mode groupValidationMode) error {
	group.AppName = strings.TrimSpace(group.AppName)
	group.Title = strings.TrimSpace(group.Title)
	legacyMode := mode == groupValidationLegacyInsert || mode == groupValidationLegacyUpdate
	rawAddressList := group.AddressList
	if !legacyMode {
		group.AddressList = strings.TrimSpace(group.AddressList)
	}
	if group.AppName == "" {
		return fmt.Errorf("请输入AppName")
	}
	if len(group.AppName) < 4 || len(group.AppName) > 64 {
		return fmt.Errorf("AppName长度限制为4~64")
	}
	if mode != groupValidationLegacyUpdate && strings.ContainsAny(group.AppName, "<>") {
		return fmt.Errorf("AppName非法")
	}
	if group.Title == "" {
		return fmt.Errorf("请输入名称")
	}
	if mode != groupValidationLegacyUpdate && strings.ContainsAny(group.Title, "<>") {
		return fmt.Errorf("名称非法")
	}
	if mode == groupValidationModern && group.AddressType != 0 && group.AddressType != 1 {
		return fmt.Errorf("地址类型无效")
	}
	if group.AddressType == 0 {
		group.AddressList = ""
		return nil
	}
	if strings.TrimSpace(group.AddressList) == "" {
		return fmt.Errorf("手动录入注册方式，机器地址不可为空")
	}
	if mode != groupValidationLegacyUpdate && strings.ContainsAny(group.AddressList, "<>") {
		return fmt.Errorf("机器地址非法")
	}
	if legacyMode {
		for _, item := range strings.Split(group.AddressList, ",") {
			if strings.TrimSpace(item) == "" {
				return fmt.Errorf("机器地址格式非法")
			}
		}
		group.AddressList = rawAddressList
		return nil
	}
	addresses := make([]string, 0)
	for _, item := range strings.Split(group.AddressList, ",") {
		address := strings.TrimSpace(item)
		if address == "" {
			return fmt.Errorf("机器地址格式非法")
		}
		if !isHTTPAddress(address) {
			return fmt.Errorf("机器地址格式非法[2]")
		}
		addresses = append(addresses, address)
	}
	group.AddressList = strings.Join(addresses, ",")
	return nil
}

func isHTTPAddress(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil {
		return false
	}
	return (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

func (h Handler) deleteGroup(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	return h.deleteGroupID(c, id)
}

func (h Handler) deleteGroupByRequestID(c *fiber.Ctx) error {
	id, err := requestSingleInt64(c, "id", "ids[]", "ids")
	if err != nil {
		return legacyReturnFail(c, "请选择一条数据")
	}
	return h.deleteLegacyGroupID(c, id)
}

func (h Handler) deleteLegacyGroupID(c *fiber.Ctx, id int64) error {
	if _, err := h.repo.GetGroup(id); err != nil {
		if err == sql.ErrNoRows {
			return legacyReturnSuccess(c, nil)
		}
		return err
	}
	if err := h.repo.DeleteGroup(id); err != nil {
		if err == service.ErrDeleteGroupWithJobs {
			return legacyReturnFail(c, "拒绝删除，该执行器使用中")
		}
		if err == service.ErrDeleteLastGroup {
			return legacyReturnFail(c, "拒绝删除, 系统至少保留一个执行器")
		}
		if errors.Is(err, sql.ErrNoRows) {
			return legacyReturnSuccess(c, nil)
		}
		return err
	}
	return legacyReturnSuccess(c, nil)
}

func (h Handler) deleteGroupID(c *fiber.Ctx, id int64) error {
	if err := h.repo.DeleteGroup(id); err != nil {
		if err == service.ErrDeleteGroupWithJobs {
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "当前执行器下仍有关联任务，不能删除"})
		}
		if err == service.ErrDeleteLastGroup {
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "至少保留一个执行器"})
		}
		return err
	}
	return h.deletedGroupResponse(c, id)
}

func (h Handler) deletedGroupResponse(c *fiber.Ctx, id int64) error {
	summary := "执行器已删除"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "id": id, "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) groupByID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	if !canAccessGroup(c.Locals("claims").(*auth.Claims), id) {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无执行器权限"})
	}
	group, err := h.repo.GetGroup(id)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": group})
}

func (h Handler) loadGroupByRequestID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	group, err := h.repo.GetGroupStored(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return legacyReturnFail(c, "")
		}
		return err
	}
	content := legacyJobGroup(*group)
	return c.JSON(fiber.Map{"code": 200, "data": content, "content": content, "msg": "Success"})
}

func (h Handler) jobs(c *fiber.Ctx) error {
	filter := parseJobListFilter(c)
	legacy := c.Path() == "/jobinfo/pageList"
	claims := c.Locals("claims").(*auth.Claims)
	if legacy && claims.Role != 1 && (filter.JobGroup <= 0 || !canAccessGroup(claims, filter.JobGroup)) {
		return legacyReturnFail(c, "权限拦截")
	}
	rows, err := h.repo.ListJobs()
	if err != nil {
		return err
	}
	if !legacy && claims.Role != 1 {
		allowed := permissionSet(claims.Permission)
		filtered := rows[:0]
		for _, row := range rows {
			if allowed[row.JobGroup] {
				filtered = append(filtered, row)
			}
		}
		rows = filtered
	}
	rows = filterJobs(rows, filter)
	if legacy {
		total := len(rows)
		return c.JSON(dataTablesPage(legacyJobInfos(rows), parsePageBounds(c, total), total))
	}
	if err := h.hydrateLatestGlueForJobs(rows); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": rows})
}

func legacyJobInfos(rows []model.JobInfo) []fiber.Map {
	result := make([]fiber.Map, 0, len(rows))
	for _, row := range rows {
		result = append(result, legacyJobInfo(row))
	}
	return result
}

func legacyJobInfo(row model.JobInfo) fiber.Map {
	return fiber.Map{
		"id":                     row.ID,
		"jobGroup":               row.JobGroup,
		"jobDesc":                row.JobDesc,
		"author":                 row.Author,
		"alarmEmail":             row.AlarmEmail,
		"scheduleType":           row.ScheduleType,
		"scheduleConf":           row.ScheduleConf,
		"misfireStrategy":        row.MisfireStrategy,
		"executorRouteStrategy":  row.ExecutorRouteStrategy,
		"executorHandler":        row.ExecutorHandler,
		"executorParam":          row.ExecutorParam,
		"executorBlockStrategy":  row.ExecutorBlockStrategy,
		"executorTimeout":        row.ExecutorTimeout,
		"executorFailRetryCount": row.ExecutorFailRetryCount,
		"glueType":               row.GlueType,
		"glueSource":             row.GlueSource,
		"glueRemark":             row.GlueRemark,
		"glueUpdatetime":         row.GlueUpdatetime,
		"childJobId":             row.ChildJobID,
		"triggerStatus":          row.TriggerStatus,
		"triggerLastTime":        row.TriggerLastTime,
		"triggerNextTime":        row.TriggerNextTime,
		"addTime":                row.CreatedAt,
		"updateTime":             row.UpdatedAt,
	}
}

func (h Handler) hydrateLatestGlueForJobs(rows []model.JobInfo) error {
	for i := range rows {
		if err := h.hydrateLatestGlueForJob(&rows[i]); err != nil {
			return err
		}
	}
	return nil
}

func (h Handler) hydrateLatestGlueForJob(job *model.JobInfo) error {
	glue, err := h.repo.CurrentGlue(*job)
	if err != nil {
		return err
	}
	if glue == nil {
		return nil
	}
	job.GlueSource = glue.GlueSource
	job.GlueRemark = glue.GlueRemark
	updateTime := glue.UpdateTime
	job.GlueUpdatetime = &updateTime
	return nil
}

type jobListFilter struct {
	JobGroup        int64
	TriggerStatus   *int
	JobDesc         string
	ExecutorHandler string
	Author          string
}

func parseJobListFilter(c *fiber.Ctx) jobListFilter {
	value := func(name string) string {
		if query := strings.TrimSpace(c.Query(name)); query != "" {
			return query
		}
		return strings.TrimSpace(c.FormValue(name))
	}
	filter := jobListFilter{
		JobDesc:         value("jobDesc"),
		ExecutorHandler: value("executorHandler"),
		Author:          value("author"),
	}
	if id, err := strconv.ParseInt(value("jobGroup"), 10, 64); err == nil && id > 0 {
		filter.JobGroup = id
	}
	if status, err := strconv.Atoi(value("triggerStatus")); err == nil && status >= 0 {
		filter.TriggerStatus = &status
	}
	return filter
}

func filterJobs(rows []model.JobInfo, filter jobListFilter) []model.JobInfo {
	filtered := rows[:0]
	for _, row := range rows {
		if filter.JobGroup > 0 && row.JobGroup != filter.JobGroup {
			continue
		}
		if filter.TriggerStatus != nil && row.TriggerStatus != *filter.TriggerStatus {
			continue
		}
		if !containsFold(row.JobDesc, filter.JobDesc) ||
			!containsFold(row.ExecutorHandler, filter.ExecutorHandler) ||
			!containsFold(row.Author, filter.Author) {
			continue
		}
		filtered = append(filtered, row)
	}
	return filtered
}

func (h Handler) saveJob(c *fiber.Ctx) error {
	legacy := isLegacyJobInfoPath(c)
	var job model.JobInfo
	if len(c.Body()) > 0 || !legacy {
		if err := c.BodyParser(&job); err != nil {
			if legacy {
				return legacyReturnFail(c, "请求格式错误")
			}
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
		}
	}
	if legacy {
		applyLegacyJobInfoRequest(c, &job)
	}
	if legacy {
		switch c.Path() {
		case "/jobinfo/insert", "/jobinfo/add":
			job.ID = 0
		case "/jobinfo/update":
		}
	}
	if legacy {
		if !canAccessGroup(c.Locals("claims").(*auth.Claims), job.JobGroup) {
			return legacyReturnFail(c, "权限拦截")
		}
		if err := h.validateAndNormalizeLegacyJob(c, &job); err != nil {
			return legacyJobError(c, err)
		}
	} else if err := h.validateAndNormalizeJob(c, &job); err != nil {
		if err == errJobGroupMissing {
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "执行器不存在"})
		}
		var childPermissionErr childJobPermissionError
		if errors.As(err, &childPermissionErr) {
			return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无子任务权限"})
		}
		if err == sql.ErrNoRows {
			return err
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": err.Error()})
	}
	if !legacy && !canAccessGroup(c.Locals("claims").(*auth.Claims), job.JobGroup) {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无执行器权限"})
	}
	summary := "任务已更新"
	if job.ID == 0 {
		summary = "任务已创建"
	}
	if err := h.repo.SaveJob(&job); err != nil {
		return err
	}
	if legacy {
		if job.ID > 0 && (c.Path() == "/jobinfo/insert" || c.Path() == "/jobinfo/add") {
			return legacyReturnSuccess(c, strconv.FormatInt(job.ID, 10))
		}
		return legacyReturnSuccess(c, nil)
	}
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "id": job.ID, "summary": summary}, "content": summary, "msg": summary})
}

var errJobGroupMissing = fmt.Errorf("执行器不存在")

type childJobPermissionError struct {
	message string
}

func (e childJobPermissionError) Error() string {
	return e.message
}

func normalizeJobDefaults(job *model.JobInfo) {
	job.JobDesc = strings.TrimSpace(job.JobDesc)
	job.Author = strings.TrimSpace(job.Author)
	job.ScheduleType = strings.ToUpper(strings.TrimSpace(job.ScheduleType))
	job.ScheduleConf = strings.TrimSpace(job.ScheduleConf)
	job.MisfireStrategy = strings.ToUpper(strings.TrimSpace(job.MisfireStrategy))
	job.ExecutorRouteStrategy = strings.ToUpper(strings.TrimSpace(job.ExecutorRouteStrategy))
	job.ExecutorHandler = strings.TrimSpace(job.ExecutorHandler)
	job.ExecutorBlockStrategy = strings.ToUpper(strings.TrimSpace(job.ExecutorBlockStrategy))
	job.GlueType = strings.ToUpper(strings.TrimSpace(job.GlueType))
	job.GlueSource = strings.TrimSpace(job.GlueSource)
	job.GlueRemark = strings.TrimSpace(job.GlueRemark)
	if job.ScheduleType == "" {
		job.ScheduleType = "CRON"
	}
	if job.MisfireStrategy == "" {
		job.MisfireStrategy = "DO_NOTHING"
	}
	if job.ExecutorRouteStrategy == "" {
		job.ExecutorRouteStrategy = "FIRST"
	}
	if job.ExecutorBlockStrategy == "" {
		job.ExecutorBlockStrategy = "SERIAL_EXECUTION"
	}
	if job.GlueType == "" {
		job.GlueType = "BEAN"
	}
}

func (h Handler) validateAndNormalizeJob(c *fiber.Ctx, job *model.JobInfo) error {
	normalizeJobDefaults(job)
	if job.JobGroup <= 0 {
		return fmt.Errorf("执行器必填")
	}
	if _, err := h.repo.GetGroup(job.JobGroup); err != nil {
		if err == sql.ErrNoRows {
			return errJobGroupMissing
		}
		return err
	}
	if job.JobDesc == "" {
		return fmt.Errorf("任务描述必填")
	}
	if job.Author == "" {
		return fmt.Errorf("负责人必填")
	}
	if !allowedValue(job.ScheduleType, "NONE", "CRON", "FIX_RATE") {
		return fmt.Errorf("调度类型无效")
	}
	if job.ScheduleType != "NONE" {
		if job.ScheduleConf == "" {
			return fmt.Errorf("调度配置必填")
		}
		if _, err := scheduler.NextTriggerTimes(job.ScheduleType, job.ScheduleConf, time.Now(), 1); err != nil {
			return fmt.Errorf("调度配置无效: %s", err.Error())
		}
	}
	if !allowedValue(job.GlueType, "BEAN", "GLUE_GROOVY", "GLUE_SHELL", "GLUE_PYTHON", "GLUE_PYTHON2", "GLUE_NODEJS", "GLUE_POWERSHELL", "GLUE_PHP") {
		return fmt.Errorf("运行模式无效")
	}
	if job.GlueType == "BEAN" && job.ExecutorHandler == "" {
		return fmt.Errorf("JobHandler 必填")
	}
	if !allowedValue(job.ExecutorRouteStrategy, "FIRST", "LAST", "ROUND", "RANDOM", "CONSISTENT_HASH", "LEAST_FREQUENTLY_USED", "LEAST_RECENTLY_USED", "FAILOVER", "BUSYOVER", "SHARDING_BROADCAST") {
		return fmt.Errorf("路由策略无效")
	}
	if !allowedValue(job.MisfireStrategy, "DO_NOTHING", "FIRE_ONCE_NOW") {
		return fmt.Errorf("调度过期策略无效")
	}
	if !allowedValue(job.ExecutorBlockStrategy, "SERIAL_EXECUTION", "DISCARD_LATER", "COVER_EARLY") {
		return fmt.Errorf("阻塞处理策略无效")
	}
	if childJobID, err := h.normalizeChildJobID(c, job.ID, job.ChildJobID); err != nil {
		return err
	} else {
		job.ChildJobID = childJobID
	}
	if job.ID > 0 {
		existing, err := h.repo.GetJob(job.ID)
		if err != nil {
			return err
		}
		job.TriggerNextTime = existing.TriggerNextTime
		if existing.TriggerStatus == 1 && (job.ScheduleType != existing.ScheduleType || job.ScheduleConf != existing.ScheduleConf) {
			nextTriggerTime, err := nextStartTriggerTime(*job, time.Now())
			if err != nil {
				return err
			}
			job.TriggerNextTime = nextTriggerTime
		}
	}
	return nil
}

func normalizeLegacyJobInput(job *model.JobInfo) {
	job.JobDesc = strings.TrimSpace(job.JobDesc)
	job.Author = strings.TrimSpace(job.Author)
	job.ScheduleType = strings.TrimSpace(job.ScheduleType)
	job.ScheduleConf = strings.TrimSpace(job.ScheduleConf)
	job.MisfireStrategy = strings.TrimSpace(job.MisfireStrategy)
	job.ExecutorRouteStrategy = strings.TrimSpace(job.ExecutorRouteStrategy)
	job.ExecutorHandler = strings.TrimSpace(job.ExecutorHandler)
	job.ExecutorBlockStrategy = strings.TrimSpace(job.ExecutorBlockStrategy)
	job.GlueType = strings.TrimSpace(job.GlueType)
}

func (h Handler) validateAndNormalizeLegacyJob(c *fiber.Ctx, job *model.JobInfo) error {
	normalizeLegacyJobInput(job)
	update := c.Path() == "/jobinfo/update"
	if !update {
		if _, err := h.repo.GetGroup(job.JobGroup); err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("请选择执行器")
			}
			return err
		}
	}
	if job.JobDesc == "" {
		return fmt.Errorf("请输入任务描述")
	}
	if job.Author == "" {
		return fmt.Errorf("请输入负责人")
	}
	if err := validateLegacyJobSchedule(job); err != nil {
		return err
	}
	if !update {
		if !allowedValue(job.GlueType, "BEAN", "GLUE_GROOVY", "GLUE_SHELL", "GLUE_PYTHON", "GLUE_PYTHON2", "GLUE_NODEJS", "GLUE_POWERSHELL", "GLUE_PHP") {
			return fmt.Errorf("运行模式非法")
		}
		if job.GlueType == "BEAN" && job.ExecutorHandler == "" {
			return fmt.Errorf("请输入JobHandler")
		}
		if job.GlueType == "GLUE_SHELL" && job.GlueSource != "" {
			job.GlueSource = strings.ReplaceAll(job.GlueSource, "\r", "")
		}
	}
	if !allowedValue(job.ExecutorRouteStrategy, "FIRST", "LAST", "ROUND", "RANDOM", "CONSISTENT_HASH", "LEAST_FREQUENTLY_USED", "LEAST_RECENTLY_USED", "FAILOVER", "BUSYOVER", "SHARDING_BROADCAST") {
		return fmt.Errorf("路由策略非法")
	}
	if !allowedValue(job.MisfireStrategy, "DO_NOTHING", "FIRE_ONCE_NOW") {
		return fmt.Errorf("调度过期策略非法")
	}
	if !allowedValue(job.ExecutorBlockStrategy, "SERIAL_EXECUTION", "DISCARD_LATER", "COVER_EARLY") {
		return fmt.Errorf("阻塞处理策略非法")
	}
	if childJobID, err := h.normalizeChildJobID(c, job.ID, job.ChildJobID); err != nil {
		return err
	} else {
		job.ChildJobID = childJobID
	}
	if update {
		if _, err := h.repo.GetGroup(job.JobGroup); err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("执行器非法")
			}
			return err
		}
		existing, err := h.repo.GetJob(job.ID)
		if err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("任务ID不存在")
			}
			return err
		}
		job.GlueType = existing.GlueType
		job.GlueSource = existing.GlueSource
		job.GlueRemark = existing.GlueRemark
		job.GlueUpdatetime = existing.GlueUpdatetime
		job.TriggerNextTime = existing.TriggerNextTime
		if existing.TriggerStatus == 1 && (job.ScheduleType != existing.ScheduleType || job.ScheduleConf != existing.ScheduleConf) {
			nextTriggerTime, err := nextStartTriggerTime(*job, time.Now())
			if err != nil {
				return fmt.Errorf("调度类型非法")
			}
			job.TriggerNextTime = nextTriggerTime
		}
	}
	return nil
}

func validateLegacyJobSchedule(job *model.JobInfo) error {
	if !allowedValue(job.ScheduleType, "NONE", "CRON", "FIX_RATE") {
		return fmt.Errorf("调度类型非法")
	}
	switch job.ScheduleType {
	case "CRON":
		if _, err := scheduler.NextTriggerTimes(job.ScheduleType, job.ScheduleConf, time.Now(), 1); err != nil {
			return fmt.Errorf("Cron非法")
		}
	case "FIX_RATE":
		if _, err := scheduler.NextTriggerTimes(job.ScheduleType, job.ScheduleConf, time.Now(), 1); err != nil {
			return fmt.Errorf("调度类型非法")
		}
	}
	return nil
}

func allowedValue(value string, allowed ...string) bool {
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}

func (h Handler) normalizeChildJobID(c *fiber.Ctx, currentJobID int64, childJobID string) (string, error) {
	childJobID = strings.TrimSpace(childJobID)
	if childJobID == "" {
		return "", nil
	}
	claims := c.Locals("claims").(*auth.Claims)
	ids := make([]string, 0)
	for _, item := range strings.Split(childJobID, ",") {
		trimmed := strings.TrimSpace(item)
		id, ok := parseChildJobIDToken(trimmed)
		if !ok {
			return "", fmt.Errorf("子任务ID(%s)非法", trimmed)
		}
		if currentJobID > 0 && id == currentJobID {
			return "", fmt.Errorf("子任务ID(%d)非法", id)
		}
		child, err := h.repo.GetJob(id)
		if err != nil {
			if err == sql.ErrNoRows {
				return "", fmt.Errorf("子任务ID(%s)不存在", trimmed)
			}
			return "", err
		}
		if !canAccessGroup(claims, child.JobGroup) {
			return "", childJobPermissionError{message: fmt.Sprintf("子任务ID(%s)权限拦截", trimmed)}
		}
		if isLegacyJobInfoPath(c) {
			ids = append(ids, trimmed)
		} else {
			ids = append(ids, strconv.FormatInt(id, 10))
		}
	}
	return strings.Join(ids, ","), nil
}

func parseChildJobIDToken(token string) (int64, bool) {
	if token == "" {
		return 0, false
	}
	for _, ch := range token {
		if ch < '0' || ch > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseInt(token, 10, 64)
	return id, err == nil && id > 0
}

func (h Handler) deleteJob(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	return h.deleteJobID(c, id)
}

func (h Handler) deleteJobByRequestID(c *fiber.Ctx) error {
	id, err := requestSingleInt64(c, "id", "ids[]", "ids")
	if err != nil {
		if isLegacyJobInfoPath(c) {
			return legacyReturnFail(c, "请选择一条数据")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	if c.Path() == "/jobinfo/remove" || c.Path() == "/jobinfo/delete" {
		return h.deleteLegacyJobID(c, id)
	}
	return h.deleteJobID(c, id)
}

func (h Handler) deleteLegacyJobID(c *fiber.Ctx, id int64) error {
	if ok, err := h.canAccessJob(c, id); err != nil {
		if err == sql.ErrNoRows {
			return legacyReturnSuccess(c, nil)
		}
		return err
	} else if !ok {
		return legacyReturnFail(c, "权限拦截")
	}
	if err := h.repo.DeleteJobLegacy(id); err != nil {
		return err
	}
	return legacyReturnSuccess(c, nil)
}

func (h Handler) deleteJobID(c *fiber.Ctx, id int64) error {
	if ok, err := h.canAccessJob(c, id); err != nil {
		return err
	} else if !ok {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无任务权限"})
	}
	if err := h.repo.DeleteJob(id); err != nil {
		if err == service.ErrDeleteJobReferencedByChild {
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "当前任务仍被其他任务配置为子任务，不能删除"})
		}
		return err
	}
	return h.deletedJobResponse(c, id)
}

func (h Handler) deletedJobResponse(c *fiber.Ctx, id int64) error {
	summary := "任务已删除"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "id": id, "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) jobByID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	if ok, err := h.canAccessJob(c, id); err != nil {
		return err
	} else if !ok {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无任务权限"})
	}
	job, err := h.repo.GetJob(id)
	if err != nil {
		return err
	}
	if err := h.hydrateLatestGlueForJob(job); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": job, "content": job})
}

func (h Handler) getGlue(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if ok, err := h.canAccessJob(c, id); err != nil {
		return err
	} else if !ok {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无任务权限"})
	}
	job, err := h.repo.GetJob(id)
	if err != nil {
		return err
	}
	glue, err := h.repo.CurrentGlue(*job)
	if err != nil {
		return err
	}
	if glue == nil {
		glue = &model.JobGlue{JobID: id, GlueType: job.GlueType, GlueRemark: "init"}
	}
	return c.JSON(fiber.Map{"code": 200, "data": glue, "content": glue})
}

func (h Handler) listGlue(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if ok, err := h.canAccessJob(c, id); err != nil {
		return err
	} else if !ok {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无任务权限"})
	}
	rows, err := h.repo.ListGlue(id)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": rows, "content": rows})
}

func (h Handler) getGlueByRequestID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "jobId", "id")
	if err != nil {
		return legacyReturnFail(c, "任务ID非法")
	}
	job, err := h.repo.GetJob(id)
	if err != nil {
		if err == sql.ErrNoRows {
			return legacyReturnFail(c, "任务ID非法")
		}
		return err
	}
	if err := h.hydrateLatestGlueForJob(job); err != nil {
		return err
	}
	if strings.EqualFold(strings.TrimSpace(job.GlueType), "BEAN") {
		return legacyReturnFail(c, "该任务非GLUE模式")
	}
	if !canAccessGroup(c.Locals("claims").(*auth.Claims), job.JobGroup) {
		return legacyReturnFail(c, "权限拦截")
	}
	glue, err := h.repo.CurrentGlue(*job)
	if err != nil {
		return err
	}
	if glue == nil {
		glue = &model.JobGlue{JobID: id, GlueType: job.GlueType, GlueRemark: "init"}
	}
	history, err := h.repo.ListGlue(id)
	if err != nil {
		return err
	}
	content := fiber.Map{
		"jobInfo":     job,
		"glue":        glue,
		"glueTypes":   legacyGlueTypes(),
		"jobLogGlues": history,
		"history":     history,
	}
	return c.JSON(fiber.Map{"code": 200, "data": content, "content": content})
}

func legacyGlueTypes() []fiber.Map {
	return []fiber.Map{
		{"name": "BEAN", "desc": "BEAN", "isScript": false, "cmd": nil, "suffix": nil},
		{"name": "GLUE_GROOVY", "desc": "GLUE(Java)", "isScript": false, "cmd": nil, "suffix": nil},
		{"name": "GLUE_SHELL", "desc": "GLUE(Shell)", "isScript": true, "cmd": "bash", "suffix": ".sh"},
		{"name": "GLUE_PYTHON", "desc": "GLUE(Python3)", "isScript": true, "cmd": "python3", "suffix": ".py"},
		{"name": "GLUE_PYTHON2", "desc": "GLUE(Python2)", "isScript": true, "cmd": "python", "suffix": ".py"},
		{"name": "GLUE_NODEJS", "desc": "GLUE(Nodejs)", "isScript": true, "cmd": "node", "suffix": ".js"},
		{"name": "GLUE_POWERSHELL", "desc": "GLUE(PowerShell)", "isScript": true, "cmd": "powershell", "suffix": ".ps1"},
		{"name": "GLUE_PHP", "desc": "GLUE(PHP)", "isScript": true, "cmd": "php", "suffix": ".php"},
	}
}

func (h Handler) saveGlue(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	return h.saveGlueID(c, id)
}

func (h Handler) saveGlueByRequestID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id", "jobId")
	if err != nil {
		return legacyReturnFail(c, "任务ID非法")
	}
	return h.saveGlueID(c, id)
}

func (h Handler) saveGlueID(c *fiber.Ctx, id int64) error {
	legacy := c.Path() == "/jobcode/save"
	if !legacy {
		if ok, err := h.canAccessJob(c, id); err != nil {
			return err
		} else if !ok {
			return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无任务权限"})
		}
	}
	var glue model.JobGlue
	if len(c.Body()) > 0 || !legacy {
		if err := c.BodyParser(&glue); err != nil {
			if legacy {
				return legacyReturnFail(c, "请求格式错误")
			}
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
		}
	}
	if legacy {
		if glue.GlueSource == "" {
			setRawStringFromRequest(c, &glue.GlueSource, "glueSource")
		}
		if glue.GlueRemark == "" {
			setRawStringFromRequest(c, &glue.GlueRemark, "glueRemark")
		}
	}
	glue.GlueType = ""
	trimmedSource := strings.TrimSpace(glue.GlueSource)
	trimmedRemark := strings.TrimSpace(glue.GlueRemark)
	if trimmedSource == "" {
		if legacy {
			return legacyReturnFail(c, "请输入GLUE源码")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "GLUE 源码必填"})
	}
	if trimmedRemark == "" {
		if legacy {
			return legacyReturnFail(c, "请输入源码备注")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "GLUE 备注必填"})
	}
	if len(glue.GlueRemark) < 4 || len(glue.GlueRemark) > 100 {
		if legacy {
			return legacyReturnFail(c, "源码备注长度限制为4~100")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "GLUE 备注长度需在 4 到 100 位之间"})
	}
	job, err := h.repo.GetJob(id)
	if err != nil {
		if legacy && err == sql.ErrNoRows {
			return legacyReturnFail(c, "任务ID非法")
		}
		return err
	}
	if legacy && !canAccessGroup(c.Locals("claims").(*auth.Claims), job.JobGroup) {
		return legacyReturnFail(c, "权限拦截")
	}
	glue.JobID = id
	glue.GlueType = job.GlueType
	if err := h.repo.SaveGlue(glue); err != nil {
		if legacy && err == sql.ErrNoRows {
			return legacyReturnFail(c, "任务ID非法")
		}
		return err
	}
	if legacy {
		return legacyReturnSuccess(c, nil)
	}
	summary := "GLUE 已保存"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "id": id, "summary": summary, "title": glue.GlueType}, "content": summary, "msg": summary})
}

func (h Handler) startJob(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	return h.startJobID(c, id)
}

func (h Handler) startJobByRequestID(c *fiber.Ctx) error {
	id, err := requestSingleInt64(c, "id", "ids[]", "ids")
	if err != nil {
		if isLegacyJobInfoPath(c) {
			return legacyReturnFail(c, "请选择一条数据")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	return h.startJobID(c, id)
}

func (h Handler) startJobID(c *fiber.Ctx, id int64) error {
	job, err := h.repo.GetJob(id)
	if err != nil {
		if isLegacyJobInfoPath(c) && err == sql.ErrNoRows {
			return legacyReturnFail(c, "任务ID非法")
		}
		return err
	}
	if !canAccessGroup(c.Locals("claims").(*auth.Claims), job.JobGroup) {
		if isLegacyJobInfoPath(c) {
			return legacyReturnFail(c, "权限拦截")
		}
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无任务权限"})
	}
	nextTriggerTime, err := nextStartTriggerTime(*job, time.Now())
	if err != nil {
		if isLegacyJobInfoPath(c) {
			return legacyReturnFail(c, legacyStartJobErrorMessage(err))
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": err.Error()})
	}
	if err := h.repo.SetJobScheduleState(id, 1, 0, nextTriggerTime); err != nil {
		return err
	}
	if isLegacyJobInfoPath(c) {
		return legacyReturnSuccess(c, nil)
	}
	summary := "任务已启动"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"id": id, "status": "started", "summary": summary, "triggerNextTime": nextTriggerTime}, "content": summary, "msg": summary})
}

func (h Handler) stopJob(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	return h.stopJobID(c, id)
}

func (h Handler) stopJobByRequestID(c *fiber.Ctx) error {
	id, err := requestSingleInt64(c, "id", "ids[]", "ids")
	if err != nil {
		if isLegacyJobInfoPath(c) {
			return legacyReturnFail(c, "请选择一条数据")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	return h.stopJobID(c, id)
}

func (h Handler) stopJobID(c *fiber.Ctx, id int64) error {
	job, err := h.repo.GetJob(id)
	if err != nil {
		if isLegacyJobInfoPath(c) && err == sql.ErrNoRows {
			return legacyReturnFail(c, "任务ID非法")
		}
		return err
	}
	if !canAccessGroup(c.Locals("claims").(*auth.Claims), job.JobGroup) {
		if isLegacyJobInfoPath(c) {
			return legacyReturnFail(c, "权限拦截")
		}
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无任务权限"})
	}
	if err := h.repo.SetJobScheduleState(id, 0, 0, 0); err != nil {
		return err
	}
	if isLegacyJobInfoPath(c) {
		return legacyReturnSuccess(c, nil)
	}
	summary := "任务已停止"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"id": id, "status": "stopped", "summary": summary, "triggerNextTime": 0}, "content": summary, "msg": summary})
}

func nextStartTriggerTime(job model.JobInfo, now time.Time) (int64, error) {
	scheduleType := strings.ToUpper(strings.TrimSpace(job.ScheduleType))
	if scheduleType == "" || scheduleType == "NONE" {
		return 0, fmt.Errorf("调度类型为 NONE，不能启动调度")
	}
	times, err := scheduler.NextTriggerTimes(job.ScheduleType, job.ScheduleConf, now.Add(scheduleStartPreRead), 1)
	if err != nil {
		return 0, fmt.Errorf("调度配置无效: %s", err.Error())
	}
	if len(times) == 0 {
		return 0, fmt.Errorf("调度配置无效: 未找到下一次触发时间")
	}
	return times[0].UnixMilli(), nil
}

func legacyStartJobErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if strings.Contains(msg, "NONE") {
		return "当前调度类型禁止启动"
	}
	if strings.Contains(msg, "调度配置无效") {
		return "调度类型非法"
	}
	return msg
}

func (h Handler) triggerJob(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	return h.triggerJobID(c, id)
}

func (h Handler) triggerJobByRequestID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		if isLegacyJobInfoPath(c) {
			return legacyReturnFail(c, "id 必填")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	if _, ok := requestValueWithPresence(c, "executorParam"); !ok {
		return legacyReturnFail(c, "executorParam 必填")
	}
	if _, ok := requestValueWithPresence(c, "addressList"); !ok {
		return legacyReturnFail(c, "addressList 必填")
	}
	return h.triggerJobID(c, id)
}

func (h Handler) triggerJobID(c *fiber.Ctx, id int64) error {
	if ok, err := h.canAccessJob(c, id); err != nil {
		if isLegacyJobInfoPath(c) && err == sql.ErrNoRows {
			return legacyReturnFail(c, "任务ID非法")
		}
		return err
	} else if !ok {
		if isLegacyJobInfoPath(c) {
			return legacyReturnFail(c, "权限拦截")
		}
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无任务权限"})
	}
	if len(c.Body()) > 0 {
		var body map[string]interface{}
		if err := c.BodyParser(&body); err != nil {
			if isLegacyJobInfoPath(c) {
				return legacyReturnFail(c, "请求格式错误")
			}
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
		}
	}
	executorParam, executorParamPresent := requestRawValueWithPresence(c, "executorParam")
	addressList, _ := requestValueWithPresence(c, "addressList")
	result, err := trigger.NewRunnerWithDispatcher(h.cfg, h.repo, h.triggerDispatcher).TriggerWithOptionsAsync(id, trigger.ManualTriggerOptions{
		ExecutorParam:        executorParam,
		ExecutorParamPresent: executorParamPresent,
		AddressList:          addressList,
	})
	if err != nil {
		if isLegacyJobInfoPath(c) {
			return legacyReturnFail(c, err.Error())
		}
		return err
	}
	if isLegacyJobInfoPath(c) {
		return legacyReturnSuccess(c, nil)
	}
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"id": id, "logId": result.LogID, "logIds": result.LogIDs, "childLogIds": result.ChildLogIDs, "status": result.Status, "summary": result.Summary}, "content": result.Summary, "msg": result.Summary})
}

func (h Handler) nextTriggerTime(c *fiber.Ctx) error {
	scheduleType := strings.TrimSpace(firstRequestValue(c, "scheduleType"))
	scheduleConf := strings.TrimSpace(firstRequestValue(c, "scheduleConf"))
	legacy := c.Path() == "/jobinfo/nextTriggerTime"
	if scheduleType == "" || scheduleConf == "" {
		result := []string{}
		return c.JSON(fiber.Map{"code": 200, "data": result, "content": result})
	}
	if legacy && !legacyComputableScheduleType(scheduleType) {
		result := []string{}
		return c.JSON(fiber.Map{"code": 200, "data": result, "content": result})
	}
	times, err := scheduler.NextTriggerTimes(scheduleType, scheduleConf, time.Now(), 5)
	if err != nil {
		if legacy {
			return legacyReturnFail(c, "调度类型非法"+err.Error())
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "调度配置无效: " + err.Error()})
	}
	result := make([]string, 0, len(times))
	for _, item := range times {
		result = append(result, item.Format("2006-01-02 15:04:05"))
	}
	return c.JSON(fiber.Map{"code": 200, "data": result, "content": result})
}

func legacyComputableScheduleType(scheduleType string) bool {
	switch strings.TrimSpace(scheduleType) {
	case "CRON", "FIX_RATE":
		return true
	default:
		return false
	}
}

func (h Handler) logs(c *fiber.Ctx) error {
	filter := parseLogListFilter(c)
	claims := c.Locals("claims").(*auth.Claims)
	legacy := c.Path() == "/joblog/pageList"
	if legacy {
		filter.HandlerSearch = ""
		filter.TriggerCode = nil
		filter.HandleCode = nil
	}
	if legacy && claims.Role != 1 && (filter.JobGroup <= 0 || !canAccessGroup(claims, filter.JobGroup)) {
		return legacyReturnFail(c, "权限拦截")
	}
	if !legacy && claims.Role != 1 {
		filter.AllowedJobGroups = allowedGroups(claims.Permission)
	}
	if legacy {
		bounds := parsePageBounds(c, -1)
		page, err := h.repo.ListLogsPage(filter, bounds.Start, bounds.Length)
		if err != nil {
			return err
		}
		return c.JSON(legacyPageModel(page.Rows, page.Total))
	}
	page, err := h.repo.ListLogsPage(filter, 0, -1)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": page.Rows})
}

func (h Handler) logDetail(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	row, err := h.repo.GetLog(id)
	if err != nil {
		return err
	}
	if !canAccessGroup(c.Locals("claims").(*auth.Claims), row.JobGroup) {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无执行器权限"})
	}
	return c.JSON(fiber.Map{"code": 200, "data": row, "content": row})
}

func (h Handler) logDetailPageByRequestID(c *fiber.Ctx) error {
	legacy := strings.EqualFold(c.Path(), "/joblog/logDetailPage")
	id, err := requestInt64(c, "id", "logId")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "logId 必填"})
	}
	row, err := h.repo.GetLog(id)
	if err != nil {
		return err
	}
	if !canAccessGroup(c.Locals("claims").(*auth.Claims), row.JobGroup) {
		if legacy {
			return legacyReturnFail(c, "权限拦截")
		}
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无执行器权限"})
	}
	var jobInfo interface{}
	if legacy {
		job, err := h.repo.GetJob(row.JobID)
		if err != nil {
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		} else {
			jobInfo = legacyJobInfo(*job)
		}
	}
	content := fiber.Map{
		"triggerCode": row.TriggerCode,
		"handleCode":  row.HandleCode,
		"logId":       row.ID,
		"log":         row,
	}
	if legacy {
		content["jobInfo"] = jobInfo
	}
	return c.JSON(fiber.Map{"code": 200, "data": content, "content": content})
}

type pageBounds struct {
	Start  int
	Length int
}

func parseLogListFilter(c *fiber.Ctx) service.LogListFilter {
	value := func(name string) string {
		if query := strings.TrimSpace(c.Query(name)); query != "" {
			return query
		}
		return strings.TrimSpace(c.FormValue(name))
	}
	filter := service.LogListFilter{
		HandlerSearch: value("executorHandler"),
	}
	if id, err := strconv.ParseInt(value("jobGroup"), 10, 64); err == nil && id > 0 {
		filter.JobGroup = id
	}
	if id, err := strconv.ParseInt(value("jobId"), 10, 64); err == nil && id > 0 {
		filter.JobID = id
	}
	if status, err := strconv.Atoi(value("logStatus")); err == nil && status >= 0 {
		filter.LogStatus = &status
	}
	if code, err := strconv.Atoi(value("triggerCode")); err == nil && code >= 0 {
		filter.TriggerCode = &code
	}
	if code, err := strconv.Atoi(value("handleCode")); err == nil && code >= 0 {
		filter.HandleCode = &code
	}
	if start, end := parseLogFilterTime(value("filterTime")); start != nil && end != nil {
		filter.TriggerStart = start
		filter.TriggerEnd = end
	}
	return filter
}

func parsePageBounds(c *fiber.Ctx, total int) pageBounds {
	startValue := firstRequestValue(c, "offset")
	if startValue == "" {
		startValue = firstRequestValue(c, "start")
	}
	start, err := strconv.Atoi(startValue)
	if err != nil || start < 0 {
		start = 0
	}
	lengthValue := firstRequestValue(c, "pagesize")
	if lengthValue == "" {
		lengthValue = firstRequestValue(c, "limit")
	}
	if lengthValue == "" {
		lengthValue = firstRequestValue(c, "length")
	}
	length, err := strconv.Atoi(lengthValue)
	if err != nil {
		length = 10
	}
	if length < 0 {
		if total >= 0 {
			length = total
		}
	}
	return pageBounds{Start: start, Length: length}
}

func dataTablesPage[T any](rows []T, bounds pageBounds, total int) fiber.Map {
	return legacyPageModel(paginateRows(rows, bounds), total)
}

func legacyPageModel[T any](pageRows []T, total int) fiber.Map {
	pageModel := fiber.Map{
		"total": total,
		"data":  pageRows,
	}
	return fiber.Map{
		"code":            200,
		"msg":             "Success",
		"data":            pageModel,
		"content":         pageModel,
		"recordsTotal":    total,
		"recordsFiltered": total,
		"rows":            pageRows,
	}
}

func isLegacyJobInfoPath(c *fiber.Ctx) bool {
	return strings.HasPrefix(c.Path(), "/jobinfo/")
}

func isLegacyUserWritePath(c *fiber.Ctx) bool {
	switch c.Path() {
	case "/user/insert", "/user/add", "/user/update", "/user/delete", "/user/remove":
		return true
	default:
		return false
	}
}

func isLegacyPasswordPath(c *fiber.Ctx) bool {
	switch c.Path() {
	case "/auth/updatePwd", "/user/updatePwd":
		return true
	default:
		return false
	}
}

func legacyUserSaveErrorMessage(err error) string {
	switch {
	case err == nil:
		return ""
	case err == service.ErrUserNameExists:
		return "账号重复"
	case err == service.ErrUpdateCurrentUser:
		return "禁止操作当前登录账号"
	case strings.Contains(err.Error(), "用户名必填"):
		return "请输入账号"
	case strings.Contains(err.Error(), "用户名长度"):
		return "长度限制[4-20]"
	case strings.Contains(err.Error(), "新增用户必须设置密码"):
		return "请输入密码"
	case strings.Contains(err.Error(), "密码长度"):
		return "长度限制[4-20]"
	default:
		return err.Error()
	}
}

func legacyReturnSuccess(c *fiber.Ctx, data interface{}) error {
	return c.JSON(fiber.Map{"code": 200, "msg": "Success", "data": data})
}

func legacyReturnFail(c *fiber.Ctx, msg string) error {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		msg = "Fail"
	}
	return c.JSON(fiber.Map{"code": 500, "msg": msg, "data": nil})
}

func legacyJobError(c *fiber.Ctx, err error) error {
	switch {
	case err == nil:
		return legacyReturnFail(c, "")
	case err == errJobGroupMissing:
		return legacyReturnFail(c, "执行器不存在")
	case errors.Is(err, sql.ErrNoRows):
		return legacyReturnFail(c, "任务ID非法")
	default:
		return legacyReturnFail(c, err.Error())
	}
}

func paginateRows[T any](rows []T, bounds pageBounds) []T {
	if bounds.Start >= len(rows) {
		return []T{}
	}
	end := len(rows)
	if bounds.Length >= 0 && bounds.Start+bounds.Length < end {
		end = bounds.Start + bounds.Length
	}
	return rows[bounds.Start:end]
}

func requestString(c *fiber.Ctx, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(firstRequestValue(c, name)); value != "" {
			return value
		}
	}
	return ""
}

func containsFold(value string, needle string) bool {
	return needle == "" || strings.Contains(strings.ToLower(value), strings.ToLower(needle))
}

func parseLogFilterTime(value string) (*time.Time, *time.Time) {
	parts := strings.Split(value, " - ")
	if len(parts) != 2 {
		return nil, nil
	}
	start, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(parts[0]), time.Local)
	if err != nil {
		return nil, nil
	}
	end, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(parts[1]), time.Local)
	if err != nil {
		return nil, nil
	}
	return &start, &end
}

func (h Handler) rollingLog(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	return h.rollingLogID(c, id)
}

func (h Handler) streamLog(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")
	fromLineNum, _ := strconv.Atoi(c.Query("fromLineNum", "1"))
	if fromLineNum < 1 {
		fromLineNum = 1
	}
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		current := fromLineNum
		for attempt := 0; attempt < 5; attempt++ {
			chunk, err := h.rollingLogChunk(id, current)
			if err != nil {
				_, _ = w.WriteString("event: error\n")
				_, _ = w.WriteString("data: {\"message\":\"加载日志失败\"}\n\n")
				_ = w.Flush()
				return
			}
			payload, err := json.Marshal(chunk)
			if err != nil {
				return
			}
			_, _ = w.WriteString("event: chunk\n")
			_, _ = w.WriteString("data: ")
			_, _ = w.Write(payload)
			_, _ = w.WriteString("\n\n")
			_ = w.Flush()
			if chunk.End {
				_, _ = w.WriteString("event: end\n")
				_, _ = w.WriteString("data: end\n\n")
				_ = w.Flush()
				return
			}
			if chunk.ToLineNum < current {
				return
			}
			current = chunk.ToLineNum + 1
			time.Sleep(200 * time.Millisecond)
		}
	})
	return nil
}

func (h Handler) rollingLogByRequestID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id", "logId")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "logId 必填"})
	}
	logRow, err := h.repo.GetLog(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return legacyReturnFail(c, "日志ID非法")
		}
		return err
	}
	ret, err := h.executorLogReturn(logRow, requestLineNum(c))
	if err != nil {
		return legacyReturnFail(c, err.Error())
	}
	if ret.Code != protocol.ReturnSuccessCode {
		return legacyReturnFail(c, ret.Msg)
	}
	result := ret.Flatten()
	if result.FromLineNum > result.ToLineNum && logRow.HandleCode > 0 {
		result.End = true
		result.IsEnd = true
	}
	logContent := result.LogContent
	if logContent == "" {
		logContent = result.Content
	}
	if strings.TrimSpace(logContent) != "" {
		logContent = legacyLogContent(logContent)
	}
	content := fiber.Map{
		"fromLineNum": result.FromLineNum,
		"toLineNum":   result.ToLineNum,
		"logContent":  logContent,
		"end":         result.End || result.IsEnd,
		"isEnd":       result.End || result.IsEnd,
	}
	return c.JSON(fiber.Map{
		"code":        200,
		"data":        content,
		"content":     content,
		"logContent":  content["logContent"],
		"fromLineNum": result.FromLineNum,
		"toLineNum":   result.ToLineNum,
		"end":         content["end"],
		"isEnd":       content["isEnd"],
		"msg":         "Success",
	})
}

func (h Handler) rollingLogID(c *fiber.Ctx, id int64) error {
	chunk, err := h.rollingLogChunk(id, requestLineNum(c))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"code":        200,
		"data":        chunk,
		"content":     chunk.Content,
		"fromLineNum": chunk.FromLineNum,
		"toLineNum":   chunk.ToLineNum,
		"end":         chunk.End,
	})
}

func requestLineNum(c *fiber.Ctx) int {
	fromLineNum, _ := strconv.Atoi(firstRequestValue(c, "fromLineNum"))
	if fromLineNum < 1 {
		return 1
	}
	return fromLineNum
}

func legacyLogContent(content string) string {
	replacements := map[string]string{
		"<br>": "###TAG_BR###",
		"<b>":  "###TAG_BOLD###",
		"</b>": "###TAG_BOLD_END###",
	}
	for tag, placeholder := range replacements {
		content = strings.ReplaceAll(content, tag, placeholder)
	}
	content = html.EscapeString(content)
	for tag, placeholder := range replacements {
		content = strings.ReplaceAll(content, placeholder, tag)
	}
	return content
}

func (h Handler) rollingLogChunk(id int64, fromLineNum int) (rollingLogChunk, error) {
	logRow, err := h.repo.GetLog(id)
	if err != nil {
		return rollingLogChunk{}, err
	}
	isFinished := logRow.TriggerCode != 200 || logRow.HandleCode != 0
	if logRow.ExecutorAddress != "" {
		if remoteLog, err := h.executorLog(logRow, fromLineNum); err == nil && remoteLog.Code == 200 {
			end := remoteLog.End
			if remoteLog.FromLineNum > remoteLog.ToLineNum && isFinished {
				end = true
			}
			return rollingLogChunk{
				FromLineNum: remoteLog.FromLineNum,
				ToLineNum:   remoteLog.ToLineNum,
				Content:     remoteLog.Content,
				End:         end,
			}, nil
		}
	}
	content := strings.TrimSpace(strings.Join([]string{logRow.TriggerMsg, logRow.HandleMsg}, "\n"))
	if content == "" {
		content = "暂无日志内容"
	}
	lines := strings.Split(content, "\n")
	if fromLineNum > len(lines) {
		return rollingLogChunk{
			FromLineNum: fromLineNum,
			ToLineNum:   len(lines),
			Content:     "",
			End:         isFinished,
		}, nil
	}
	return rollingLogChunk{
		FromLineNum: fromLineNum,
		ToLineNum:   len(lines),
		Content:     strings.Join(lines[fromLineNum-1:], "\n"),
		End:         isFinished,
	}, nil
}

func (h Handler) killLogByRequestID(c *fiber.Ctx) error {
	legacy := strings.EqualFold(c.Path(), "/joblog/logKill")
	id, err := requestInt64(c, "id", "logId")
	if err != nil {
		if legacy {
			return legacyReturnFail(c, "日志ID非法")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "logId 必填"})
	}
	logRow, err := h.repo.GetLog(id)
	if err != nil {
		return err
	}
	killJobID := logRow.JobID
	permissionJobGroup := logRow.JobGroup
	if legacy {
		job, err := h.repo.GetJob(logRow.JobID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return legacyReturnFail(c, "任务ID非法")
			}
			return err
		}
		killJobID = job.ID
		permissionJobGroup = job.JobGroup
	}
	if !canAccessGroup(c.Locals("claims").(*auth.Claims), permissionJobGroup) {
		if legacy {
			return legacyReturnFail(c, "权限拦截")
		}
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无执行器权限"})
	}
	if logRow.TriggerCode != 200 {
		if legacy {
			return legacyReturnFail(c, "调度失败，无法终止日志")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "仅已触发日志可终止"})
	}
	if strings.TrimSpace(logRow.ExecutorAddress) == "" {
		if legacy {
			return legacyReturnFail(c, "日志缺少执行器地址")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "日志缺少执行器地址"})
	}
	ret, err := h.executorControlClient(logRow.ExecutorAddress).Kill(protocol.KillParam{JobID: killJobID})
	if err != nil {
		if legacy {
			return legacyReturnFail(c, err.Error())
		}
		return c.Status(502).JSON(fiber.Map{"code": 502, "msg": err.Error()})
	}
	if ret.Code != 200 {
		if legacy {
			return legacyReturnFail(c, ret.Msg)
		}
		return c.Status(400).JSON(fiber.Map{"code": ret.Code, "msg": ret.Msg})
	}
	msg := "人为操作，主动终止"
	if summary := strings.TrimSpace(ret.Msg); summary != "" {
		msg += ": " + summary
	}
	if err := h.repo.UpdateLogHandle(logRow.ID, 500, msg); err != nil {
		return err
	}
	if legacy {
		return legacyReturnSuccess(c, strings.TrimSpace(ret.Msg))
	}
	return c.JSON(fiber.Map{
		"code": 200,
		"data": fiber.Map{
			"success": true,
			"summary": msg,
		},
		"legacyData": true,
		"content":    msg,
		"msg":        msg,
	})
}

func (h Handler) clearLog(c *fiber.Ctx) error {
	legacyClearLog := strings.EqualFold(c.Path(), "/joblog/clearLog")
	jobGroup, err := requestInt64(c, "jobGroup")
	if err != nil {
		if legacyClearLog {
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "jobGroup 必填"})
		}
		jobGroup = 0
	}
	jobID, err := requestInt64(c, "jobId")
	if err != nil {
		if legacyClearLog {
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "jobId 必填"})
		}
		jobID = 0
	}
	if legacyClearLog && jobID < 1 {
		return legacyReturnFail(c, "请选择任务")
	}
	clearType, err := requestInt64(c, "type")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "清理类型必填"})
	}
	if !canAccessGroup(c.Locals("claims").(*auth.Claims), jobGroup) {
		if legacyClearLog {
			return legacyReturnFail(c, "权限拦截")
		}
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无执行器权限"})
	}
	affected, err := h.repo.ClearLogs(jobGroup, jobID, int(clearType))
	if err == sql.ErrNoRows {
		if legacyClearLog {
			return legacyReturnFail(c, "清理类型参数异常")
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "清理类型无效"})
	}
	if err != nil {
		return err
	}
	summary := fmt.Sprintf("已清理 %d 条日志", affected)
	if legacyClearLog {
		return legacyReturnSuccess(c, nil)
	}
	return c.JSON(fiber.Map{
		"code": 200,
		"data": fiber.Map{
			"success":  true,
			"affected": affected,
			"summary":  summary,
		},
		"content": summary,
		"msg":     summary,
	})
}

func (h Handler) executorLog(logRow *model.JobLog, fromLineNum int) (*protocol.LogResult, error) {
	ret, err := h.executorLogReturn(logRow, fromLineNum)
	if err != nil {
		return nil, err
	}
	result := ret.Flatten()
	return &result, nil
}

func (h Handler) executorLogReturn(logRow *model.JobLog, fromLineNum int) (*protocol.LogReturnT, error) {
	logDateTim := int64(0)
	if logRow.TriggerTime != nil {
		logDateTim = logRow.TriggerTime.UnixMilli()
	}
	return h.executorControlClient(logRow.ExecutorAddress).LogReturn(protocol.LogParam{LogDateTim: logDateTim, LogDateTime: logDateTim, LogID: logRow.ID, FromLineNum: fromLineNum})
}

func (h Handler) executorControlClient(baseURL string) executorclient.ExecutorClient {
	return executorclient.ExecutorClient{
		BaseURL: baseURL,
		Token:   h.cfg.Executor.Token,
		Client:  &http.Client{Timeout: h.cfg.Executor.ControlRequestTimeout()},
	}
}

func (h Handler) reports(c *fiber.Ctx) error {
	overview, err := h.repo.ReportOverview()
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"code":    200,
		"data":    overview.Items,
		"content": overview.Items,
		"meta": fiber.Map{
			"summary": overview.Summary,
			"range":   overview.Range,
			"latest":  overview.Latest,
		},
	})
}

func (h Handler) chartInfo(c *fiber.Ctx) error {
	startDate, err := requestTime(c, "startDate")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "startDate 必填或格式错误"})
	}
	endDate, err := requestTime(c, "endDate")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "endDate 必填或格式错误"})
	}
	rows, err := h.repo.ListReportsBetween(startDate, endDate)
	if err != nil {
		return err
	}
	content := buildChartInfo(rows, time.Now())
	return c.JSON(fiber.Map{"code": 200, "data": content, "content": content, "msg": "Success"})
}

func requestTime(c *fiber.Ctx, name string) (time.Time, error) {
	value := strings.TrimSpace(firstRequestValue(c, name))
	if value == "" {
		return time.Time{}, strconv.ErrSyntax
	}
	formats := []string{"2006-01-02 15:04:05", "2006-01-02"}
	for _, format := range formats {
		parsed, err := time.ParseInLocation(format, value, time.Local)
		if err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, strconv.ErrSyntax
}

func buildChartInfo(rows []model.LogReport, now time.Time) fiber.Map {
	triggerDayList := make([]string, 0, len(rows))
	triggerDayCountRunningList := make([]int, 0, len(rows))
	triggerDayCountSucList := make([]int, 0, len(rows))
	triggerDayCountFailList := make([]int, 0, len(rows))
	triggerCountRunningTotal := 0
	triggerCountSucTotal := 0
	triggerCountFailTotal := 0

	if len(rows) == 0 {
		for i := -6; i <= 0; i++ {
			triggerDayList = append(triggerDayList, now.AddDate(0, 0, i).Format("2006-01-02"))
			triggerDayCountRunningList = append(triggerDayCountRunningList, 0)
			triggerDayCountSucList = append(triggerDayCountSucList, 0)
			triggerDayCountFailList = append(triggerDayCountFailList, 0)
		}
	} else {
		for _, row := range rows {
			triggerDayList = append(triggerDayList, row.TriggerDay.Format("2006-01-02"))
			triggerDayCountRunningList = append(triggerDayCountRunningList, row.RunningCount)
			triggerDayCountSucList = append(triggerDayCountSucList, row.SucCount)
			triggerDayCountFailList = append(triggerDayCountFailList, row.FailCount)
			triggerCountRunningTotal += row.RunningCount
			triggerCountSucTotal += row.SucCount
			triggerCountFailTotal += row.FailCount
		}
	}
	return fiber.Map{
		"triggerDayList":             triggerDayList,
		"triggerDayCountRunningList": triggerDayCountRunningList,
		"triggerDayCountSucList":     triggerDayCountSucList,
		"triggerDayCountFailList":    triggerDayCountFailList,
		"triggerCountRunningTotal":   triggerCountRunningTotal,
		"triggerCountSucTotal":       triggerCountSucTotal,
		"triggerCountFailTotal":      triggerCountFailTotal,
	}
}

func (h Handler) alerts(c *fiber.Ctx) error {
	rows, err := h.repo.ListAlertHistory()
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": rows, "content": rows})
}

func (h Handler) mockAlert(c *fiber.Ctx) error {
	var req struct {
		Channel         string `json:"channel"`
		Target          string `json:"target"`
		JobID           int64  `json:"jobId"`
		JobDesc         string `json:"jobDesc"`
		LogID           int64  `json:"logId"`
		ExecutorAddress string `json:"executorAddress"`
		HandleCode      int    `json:"handleCode"`
		HandleMsg       string `json:"handleMsg"`
		Status          string `json:"status"`
		ResponseBody    string `json:"responseBody"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	if strings.TrimSpace(req.Channel) == "" {
		req.Channel = "mock"
	}
	if strings.TrimSpace(req.Status) == "" {
		req.Status = "sent"
	}
	if err := h.repo.CreateAlertHistory(model.AlertHistory{
		Channel:         strings.TrimSpace(req.Channel),
		Target:          strings.TrimSpace(req.Target),
		JobID:           req.JobID,
		JobDesc:         strings.TrimSpace(req.JobDesc),
		LogID:           req.LogID,
		ExecutorAddress: strings.TrimSpace(req.ExecutorAddress),
		HandleCode:      req.HandleCode,
		HandleMsg:       strings.TrimSpace(req.HandleMsg),
		Status:          strings.TrimSpace(req.Status),
		ResponseBody:    strings.TrimSpace(req.ResponseBody),
	}); err != nil {
		return err
	}
	summary := "Mock 通知已记录"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) testAlert(c *fiber.Ctx) error {
	var req struct {
		Channel string `json:"channel"`
		Target  string `json:"target"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	channel := strings.ToLower(strings.TrimSpace(req.Channel))
	target := strings.TrimSpace(req.Target)
	if channel == "" {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "channel 必填"})
	}
	if target == "" {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "target 必填"})
	}
	if err := trigger.NewRunner(h.cfg, h.repo).SendTestAlert(channel, target); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "测试发送失败: " + err.Error()})
	}
	summary := "测试通知已发送"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "summary": summary}, "content": summary, "msg": summary})
}

func firstRequestValue(c *fiber.Ctx, name string) string {
	if value := strings.TrimSpace(c.Query(name)); value != "" {
		return value
	}
	if value := strings.TrimSpace(c.FormValue(name)); value != "" {
		return value
	}
	var body map[string]interface{}
	if err := c.BodyParser(&body); err == nil {
		if value, ok := body[name]; ok {
			return strings.TrimSpace(formatRequestScalar(value))
		}
	}
	return ""
}

func requestValueWithPresence(c *fiber.Ctx, name string) (string, bool) {
	if values := c.Context().QueryArgs().PeekMulti(name); len(values) > 0 {
		return strings.TrimSpace(string(values[0])), true
	}
	if values := c.Context().PostArgs().PeekMulti(name); len(values) > 0 {
		return strings.TrimSpace(string(values[0])), true
	}
	var body map[string]interface{}
	if err := c.BodyParser(&body); err == nil {
		if value, ok := body[name]; ok {
			return strings.TrimSpace(formatRequestScalar(value)), true
		}
	}
	return "", false
}

func requestRawValueWithPresence(c *fiber.Ctx, name string) (string, bool) {
	if values := c.Context().QueryArgs().PeekMulti(name); len(values) > 0 {
		return string(values[0]), true
	}
	if values := c.Context().PostArgs().PeekMulti(name); len(values) > 0 {
		return string(values[0]), true
	}
	var body map[string]interface{}
	if err := c.BodyParser(&body); err == nil {
		if value, ok := body[name]; ok {
			return formatRequestScalar(value), true
		}
	}
	return "", false
}

func setStringFromRequest(c *fiber.Ctx, target *string, names ...string) {
	for _, name := range names {
		if value, ok := requestValueWithPresence(c, name); ok {
			*target = value
			return
		}
	}
}

func setRawStringFromRequest(c *fiber.Ctx, target *string, names ...string) {
	for _, name := range names {
		if value, ok := requestRawValueWithPresence(c, name); ok {
			*target = value
			return
		}
	}
}

func setIntFromRequest(c *fiber.Ctx, target *int, names ...string) {
	for _, name := range names {
		value, ok := requestValueWithPresence(c, name)
		if !ok {
			continue
		}
		parsed, err := strconv.Atoi(value)
		if err != nil {
			*target = 0
			return
		}
		*target = parsed
		return
	}
}

func setInt64FromRequest(c *fiber.Ctx, target *int64, names ...string) {
	for _, name := range names {
		value, ok := requestValueWithPresence(c, name)
		if !ok {
			continue
		}
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			*target = 0
			return
		}
		*target = parsed
		return
	}
}

func applyLegacyUserRequest(c *fiber.Ctx, user *model.User, password *string) {
	setInt64FromRequest(c, &user.ID, "id")
	setStringFromRequest(c, &user.Username, "username", "userName")
	setStringFromRequest(c, password, "password")
	setIntFromRequest(c, &user.Role, "role")
	setStringFromRequest(c, &user.Permission, "permission")
}

func applyLegacyJobGroupRequest(c *fiber.Ctx, group *model.JobGroup) {
	setInt64FromRequest(c, &group.ID, "id")
	setStringFromRequest(c, &group.AppName, "appname", "appName")
	setStringFromRequest(c, &group.Title, "title")
	setIntFromRequest(c, &group.AddressType, "addressType")
	setRawStringFromRequest(c, &group.AddressList, "addressList", "registryList")
}

func applyLegacyJobInfoRequest(c *fiber.Ctx, job *model.JobInfo) {
	setInt64FromRequest(c, &job.ID, "id")
	setInt64FromRequest(c, &job.JobGroup, "jobGroup")
	setStringFromRequest(c, &job.JobDesc, "jobDesc")
	setStringFromRequest(c, &job.Author, "author")
	setStringFromRequest(c, &job.AlarmEmail, "alarmEmail")
	setStringFromRequest(c, &job.ScheduleType, "scheduleType")
	setStringFromRequest(c, &job.ScheduleConf, "scheduleConf")
	setStringFromRequest(c, &job.MisfireStrategy, "misfireStrategy")
	setStringFromRequest(c, &job.ExecutorRouteStrategy, "executorRouteStrategy")
	setStringFromRequest(c, &job.ExecutorHandler, "executorHandler")
	setRawStringFromRequest(c, &job.ExecutorParam, "executorParam")
	setStringFromRequest(c, &job.ExecutorBlockStrategy, "executorBlockStrategy")
	setIntFromRequest(c, &job.ExecutorTimeout, "executorTimeout")
	setIntFromRequest(c, &job.ExecutorFailRetryCount, "executorFailRetryCount")
	setStringFromRequest(c, &job.GlueType, "glueType")
	setRawStringFromRequest(c, &job.GlueSource, "glueSource")
	setRawStringFromRequest(c, &job.GlueRemark, "glueRemark")
	setStringFromRequest(c, &job.ChildJobID, "childJobId", "childJobID", "childJobid")
}

func formatRequestScalar(value interface{}) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		return ""
	}
}

func requestInt64(c *fiber.Ctx, names ...string) (int64, error) {
	ids := requestInt64Values(c, names...)
	if len(ids) == 0 {
		return 0, strconv.ErrSyntax
	}
	return ids[0], nil
}

func requestSingleInt64(c *fiber.Ctx, names ...string) (int64, error) {
	ids := requestInt64Values(c, names...)
	if len(ids) != 1 {
		return 0, strconv.ErrSyntax
	}
	return ids[0], nil
}

func requestInt64Values(c *fiber.Ctx, names ...string) []int64 {
	ids := make([]int64, 0, 1)
	appendID := func(value string) {
		for _, part := range strings.Split(value, ",") {
			if id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil && id > 0 {
				ids = append(ids, id)
			}
		}
	}
	for _, name := range names {
		if value := strings.TrimSpace(c.Params(name)); value != "" {
			appendID(value)
		}
		for _, value := range c.Context().QueryArgs().PeekMulti(name) {
			appendID(string(value))
		}
		for _, value := range c.Context().PostArgs().PeekMulti(name) {
			appendID(string(value))
		}
	}
	if len(ids) > 0 {
		return ids
	}
	var body map[string]interface{}
	if err := c.BodyParser(&body); err == nil {
		for _, name := range names {
			if value, ok := body[name]; ok {
				switch typed := value.(type) {
				case float64:
					if typed > 0 {
						ids = append(ids, int64(typed))
					}
				case string:
					appendID(typed)
				case []interface{}:
					for _, item := range typed {
						switch itemTyped := item.(type) {
						case float64:
							if itemTyped > 0 {
								ids = append(ids, int64(itemTyped))
							}
						case string:
							appendID(itemTyped)
						}
					}
				}
			}
		}
	}
	return ids
}

func (h Handler) registry(c *fiber.Ctx) error {
	strictAdminBiz := isNativeAdminBizPath(c)
	if strictAdminBiz && !strings.EqualFold(c.Method(), fiber.MethodPost) {
		return adminBizMethodNotSupport(c)
	}
	if strictAdminBiz && adminBizRequestBodyEmpty(c) {
		return adminBizRequestBodyEmptyResponse(c)
	}
	if !h.validExecutorToken(c) {
		return executorTokenFail(c)
	}
	var req protocol.RegistryParam
	if strictAdminBiz {
		if err := parseAdminBizRawBody(c, &req); err != nil {
			return adminBizInvokeError(c, err)
		}
	} else if err := parsePossiblyWrappedBody(c, &req); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	registryGroup, ok := normalizeRegistryGroup(req.RegistryGroup, !strictAdminBiz)
	if !ok {
		if strictAdminBiz {
			return adminBizIllegalArgument(c)
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "registryGroup 必填"})
	}
	if strings.TrimSpace(req.RegistryKey) == "" || strings.TrimSpace(req.RegistryValue) == "" {
		if strictAdminBiz {
			return adminBizIllegalArgument(c)
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "registryKey 和 registryValue 必填"})
	}
	if strictAdminBiz {
		h.enqueueRegistryWork(registryWork{
			registryGroup: registryGroup,
			registryKey:   req.RegistryKey,
			registryValue: req.RegistryValue,
		})
		return adminBizSuccess(c)
	}
	if err := h.repo.RegisterExecutorGroup(registryGroup, req.RegistryKey, req.RegistryValue); err != nil {
		return err
	}
	summary := "Success"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) registryRemove(c *fiber.Ctx) error {
	strictAdminBiz := isNativeAdminBizPath(c)
	if strictAdminBiz && !strings.EqualFold(c.Method(), fiber.MethodPost) {
		return adminBizMethodNotSupport(c)
	}
	if strictAdminBiz && adminBizRequestBodyEmpty(c) {
		return adminBizRequestBodyEmptyResponse(c)
	}
	if !h.validExecutorToken(c) {
		return executorTokenFail(c)
	}
	var req protocol.RegistryParam
	if strictAdminBiz {
		if err := parseAdminBizRawBody(c, &req); err != nil {
			return adminBizInvokeError(c, err)
		}
	} else if err := parsePossiblyWrappedBody(c, &req); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	registryGroup, ok := normalizeRegistryGroup(req.RegistryGroup, !strictAdminBiz)
	if !ok {
		if strictAdminBiz {
			return adminBizIllegalArgument(c)
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "registryGroup 必填"})
	}
	if strings.TrimSpace(req.RegistryKey) == "" || strings.TrimSpace(req.RegistryValue) == "" {
		if strictAdminBiz {
			return adminBizIllegalArgument(c)
		}
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "registryKey 和 registryValue 必填"})
	}
	if strictAdminBiz {
		h.enqueueRegistryWork(registryWork{
			remove:        true,
			registryGroup: registryGroup,
			registryKey:   req.RegistryKey,
			registryValue: req.RegistryValue,
		})
		return adminBizSuccess(c)
	}
	affected, err := h.repo.RemoveExecutorRegistryGroup(registryGroup, req.RegistryKey, req.RegistryValue)
	if err != nil {
		return err
	}
	summary := "Success"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "summary": summary, "affected": affected}, "content": summary, "msg": summary})
}

func normalizeRegistryGroup(registryGroup string, allowEmpty bool) (string, bool) {
	registryGroup = strings.TrimSpace(registryGroup)
	if registryGroup == "" {
		if allowEmpty {
			return "EXECUTOR", true
		}
		return "", false
	}
	return registryGroup, true
}

func (h Handler) callback(c *fiber.Ctx) error {
	strictAdminBiz := isNativeAdminBizPath(c)
	if strictAdminBiz && !strings.EqualFold(c.Method(), fiber.MethodPost) {
		return adminBizMethodNotSupport(c)
	}
	if strictAdminBiz && adminBizRequestBodyEmpty(c) {
		return adminBizRequestBodyEmptyResponse(c)
	}
	if !h.validExecutorToken(c) {
		return executorTokenFail(c)
	}
	var req []protocol.HandleCallbackParam
	if strictAdminBiz {
		if err := parseAdminBizRawBody(c, &req); err != nil {
			return adminBizInvokeError(c, err)
		}
	} else if err := parsePossiblyWrappedBody(c, &req); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	queued := 0
	if h.callbacks != nil {
		queued = h.callbacks.enqueue(req)
	}
	summary := "Success"
	if strictAdminBiz {
		return adminBizSuccess(c)
	}
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "summary": summary, "count": len(req), "queued": queued, "updated": 0}, "content": summary, "msg": summary})
}

func parseAdminBizRawBody(c *fiber.Ctx, target interface{}) error {
	return json.Unmarshal([]byte(strings.TrimSpace(string(c.Body()))), target)
}

func parsePossiblyWrappedBody(c *fiber.Ctx, target interface{}) error {
	body := strings.TrimSpace(string(c.Body()))
	if body == "" {
		return c.BodyParser(target)
	}
	if strings.HasPrefix(body, "{") || strings.HasPrefix(body, "[") {
		raw := []byte(body)
		if strings.HasPrefix(body, "{") {
			var envelope struct {
				Data    json.RawMessage `json:"data"`
				Content json.RawMessage `json:"content"`
			}
			if err := json.Unmarshal(raw, &envelope); err != nil {
				return err
			}
			if len(envelope.Data) > 0 && string(envelope.Data) != "null" {
				return json.Unmarshal(envelope.Data, target)
			}
			if len(envelope.Content) > 0 && string(envelope.Content) != "null" {
				return json.Unmarshal(envelope.Content, target)
			}
		}
		return json.Unmarshal(raw, target)
	}
	return c.BodyParser(target)
}

func (h Handler) enqueueRegistryWork(work registryWork) {
	if h.registries == nil {
		processRegistryWork(h.repo, work)
		return
	}
	h.registries.enqueue(work)
}

func (p *registryProcessor) enqueue(work registryWork) {
	if p == nil {
		return
	}
	select {
	case p.queue <- work:
	default:
		if p.startWorker(true, &work) {
			return
		}
		slog.Warn("registry or remove too fast; running inline")
		p.process(work)
	}
}

func (p *registryProcessor) startWorker(temporary bool, firstWork *registryWork) bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	if temporary && p.count >= registryMaxWorkerCount {
		p.mu.Unlock()
		return false
	}
	p.count++
	p.mu.Unlock()

	go p.runWorker(temporary, firstWork)
	return true
}

func (p *registryProcessor) runWorker(temporary bool, firstWork *registryWork) {
	if temporary {
		defer func() {
			p.mu.Lock()
			p.count--
			p.mu.Unlock()
		}()
	}
	if firstWork != nil {
		p.process(*firstWork)
	}
	if !temporary {
		for work := range p.queue {
			p.process(work)
		}
		return
	}
	idleTimer := time.NewTimer(registryExtraWorkerIdleWindow)
	defer idleTimer.Stop()
	for {
		select {
		case work, ok := <-p.queue:
			if !ok {
				return
			}
			p.process(work)
			if !idleTimer.Stop() {
				select {
				case <-idleTimer.C:
				default:
				}
			}
			idleTimer.Reset(registryExtraWorkerIdleWindow)
		case <-idleTimer.C:
			return
		}
	}
}

func (p *registryProcessor) process(work registryWork) {
	if p == nil || p.h == nil {
		return
	}
	processRegistryWork(p.h.repo, work)
}

func processRegistryWork(repo *service.Repository, work registryWork) {
	if repo == nil {
		return
	}
	var err error
	if work.remove {
		_, err = repo.RemoveExecutorRegistryGroup(work.registryGroup, work.registryKey, work.registryValue)
	} else {
		err = repo.RegisterExecutorGroup(work.registryGroup, work.registryKey, work.registryValue)
	}
	if err != nil {
		slog.Warn("async executor registry operation failed", "remove", work.remove, "registryGroup", work.registryGroup, "registryKey", work.registryKey, "registryValue", work.registryValue, "error", err)
	}
}

func (p *callbackProcessor) enqueue(req []protocol.HandleCallbackParam) int {
	if p == nil || len(req) == 0 {
		return 0
	}
	batch := append([]protocol.HandleCallbackParam(nil), req...)
	select {
	case p.queue <- batch:
		return len(batch)
	default:
		if p.startWorker(true, batch) {
			return len(batch)
		}
		p.process(batch)
		return len(batch)
	}
}

func (p *callbackProcessor) startWorker(extra bool, first []protocol.HandleCallbackParam) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.count >= callbackMaxWorkerCount {
		return false
	}
	p.count++
	go p.run(extra, first)
	return true
}

func (p *callbackProcessor) finishWorker() {
	p.mu.Lock()
	if p.count > 0 {
		p.count--
	}
	p.mu.Unlock()
}

func (p *callbackProcessor) run(extra bool, first []protocol.HandleCallbackParam) {
	if len(first) > 0 {
		p.process(first)
	}
	if !extra {
		for batch := range p.queue {
			p.process(batch)
		}
		return
	}
	timer := time.NewTimer(callbackExtraWorkerIdleWindow)
	defer timer.Stop()
	for {
		select {
		case batch, ok := <-p.queue:
			if !ok {
				p.finishWorker()
				return
			}
			p.process(batch)
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(callbackExtraWorkerIdleWindow)
		case <-timer.C:
			p.finishWorker()
			return
		}
	}
}

func (p *callbackProcessor) process(batch []protocol.HandleCallbackParam) {
	if p == nil || p.h == nil {
		return
	}
	for _, item := range batch {
		p.h.processCallbackItem(item)
	}
}

func (h Handler) processCallbackItem(item protocol.HandleCallbackParam) bool {
	if item.LogID <= 0 {
		return false
	}
	logRow, err := h.repo.GetLog(item.LogID)
	if err != nil {
		return false
	}
	if logRow.HandleCode > 0 {
		return false
	}
	handleMsg := callbackHandleMsg(logRow.HandleMsg, item.HandleMsg)
	if err := h.repo.UpdateLogHandle(item.LogID, item.HandleCode, handleMsg); err != nil {
		return false
	}
	if item.HandleCode == protocol.ReturnSuccessCode {
		completedMsg := h.triggerCallbackChildren(logRow, handleMsg)
		if completedMsg != handleMsg {
			_ = h.repo.UpdateLogHandle(item.LogID, item.HandleCode, completedMsg)
		}
	}
	return true
}

func isNativeAdminBizPath(c *fiber.Ctx) bool {
	switch c.Path() {
	case "/api/registry", "/api/registryRemove", "/api/callback":
		return true
	default:
		return false
	}
}

func (h Handler) adminBizOpenAPIGateway(c *fiber.Ctx) error {
	uri := strings.TrimSpace(c.Params("uri"))
	if isModernAPIEntry(uri) {
		return c.Next()
	}
	if !strings.EqualFold(c.Method(), fiber.MethodPost) {
		return adminBizMethodNotSupport(c)
	}
	if uri == "" {
		return adminBizURIMappingEmpty(c)
	}
	if adminBizRequestBodyEmpty(c) {
		return adminBizRequestBodyEmptyResponse(c)
	}
	if !h.validExecutorToken(c) {
		return executorTokenFail(c)
	}
	return c.JSON(fiber.Map{"code": protocol.ReturnFailCode, "msg": fmt.Sprintf("invalid request, uri-mapping(%s) not found.", uri)})
}

func isModernAPIEntry(uri string) bool {
	switch uri {
	case "auth", "me", "system-config", "users", "profile", "job-groups", "jobs", "logs", "reports", "alerts", "executor":
		return true
	default:
		return false
	}
}

func adminBizRequestBodyEmpty(c *fiber.Ctx) bool {
	return strings.TrimSpace(string(c.Body())) == ""
}

func adminBizSuccess(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"code": protocol.ReturnSuccessCode, "msg": "Success"})
}

func adminBizIllegalArgument(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"code": protocol.ReturnFailCode, "msg": "Illegal Argument."})
}

func adminBizInvokeError(c *fiber.Ctx, err error) error {
	return c.JSON(fiber.Map{"code": protocol.ReturnFailCode, "msg": "openapi invoke error: " + err.Error()})
}

func adminBizMethodNotSupport(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"code": protocol.ReturnFailCode, "msg": "invalid request, HttpMethod not support."})
}

func adminBizURIMappingEmpty(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"code": protocol.ReturnFailCode, "msg": "invalid request, uri-mapping empty."})
}

func adminBizRequestBodyEmptyResponse(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"code": protocol.ReturnFailCode, "msg": "invalid request, requestBody empty."})
}

func callbackHandleMsg(existing string, incoming string) string {
	if existing == "" {
		return incoming
	}
	return existing + "<br>" + incoming
}

func (h Handler) triggerCallbackChildren(logRow *model.JobLog, handleMsg string) string {
	job, err := h.repo.GetJob(logRow.JobID)
	if err != nil {
		return handleMsg
	}
	if strings.TrimSpace(job.ChildJobID) == "" {
		return handleMsg
	}
	runner := trigger.NewRunnerWithDispatcher(h.cfg, h.repo, h.triggerDispatcher)
	childSummary := formatAndTriggerCallbackChildren(runner, job.ChildJobID, logRow.JobID)
	if childSummary == "" {
		return handleMsg
	}
	return handleMsg + childSummary
}

func formatAndTriggerCallbackChildren(runner trigger.Runner, childJobID string, parentJobID int64) string {
	childTokens := strings.Split(childJobID, ",")
	if len(childTokens) == 0 {
		return ""
	}
	summary := `<br><br><span style="color:#00c0ef;" > >>>>>>>>>>>触发子任务<<<<<<<<<<< </span><br>`
	for index, rawToken := range childTokens {
		childID, ok := parseCallbackChildID(rawToken)
		if ok && childID > 0 {
			if childID == parentJobID {
				continue
			}
			_, _ = runner.TriggerWithOptionsAsyncType(childID, trigger.ManualTriggerOptions{}, trigger.TriggerTypeParent)
			summary += fmt.Sprintf("%d/%d [任务ID=%s], 触发%s, 触发备注: %s <br>", index+1, len(childTokens), rawToken, "成功", "Success")
			continue
		}
		summary += fmt.Sprintf("%d/%d [任务ID=%s], 触发失败, 触发备注: 任务ID格式错误 <br>", index+1, len(childTokens), rawToken)
	}
	return summary
}

func parseCallbackChildID(value string) (int64, bool) {
	if strings.TrimSpace(value) == "" {
		return 0, false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func (h Handler) beat(c *fiber.Ctx) error {
	if !h.validExecutorToken(c) {
		return executorTokenFail(c)
	}
	summary := "Success"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) requireAuth(c *fiber.Ctx) error {
	legacyPath := isLegacyAdminPath(c.Path())
	token := authTokenFromRequest(c)
	if token != "" {
		claims, err := auth.ParseToken(token, h.cfg.Security.JWTSecret)
		if err == nil {
			c.Locals("claims", claims)
			if isUnsafeMethod(c.Method()) && !legacyPath && !validCSRFToken(c.Get("X-CSRF-Token"), claims.CSRFToken) {
				return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "CSRF 校验失败"})
			}
			return c.Next()
		}
		if !legacyPath {
			return c.Status(401).JSON(fiber.Map{"code": 401, "msg": "未登录或会话已过期"})
		}
	}
	if legacyPath {
		claims, err := h.legacyAuthClaimsFromRequest(c)
		if err == nil {
			c.Locals("claims", claims)
			return c.Next()
		}
	}
	return c.Status(401).JSON(fiber.Map{"code": 401, "msg": "未登录或会话已过期"})
}

func isLegacyAdminPath(path string) bool {
	if path == "/" || path == "/dashboard" {
		return true
	}
	if path == "/auth/updatePwd" {
		return true
	}
	for _, prefix := range []string{"/jobgroup", "/jobinfo", "/joblog", "/jobcode", "/user", "/chartInfo", "/help"} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func authTokenFromRequest(c *fiber.Ctx) string {
	token := strings.TrimPrefix(c.Get("Authorization"), "Bearer ")
	if token == "" {
		token = c.Cookies("go_job_token")
	}
	if token == "" {
		token = strings.TrimSpace(c.Query("token"))
	}
	return token
}

func (h Handler) legacyAuthClaimsFromRequest(c *fiber.Ctx) (*auth.Claims, error) {
	token := strings.TrimSpace(c.Cookies(auth.LegacyCookieName))
	userID, signature, err := auth.ParseLegacyToken(token)
	if err != nil {
		return nil, err
	}
	user, err := h.repo.GetUser(userID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(user.Token) == "" || subtle.ConstantTimeCompare([]byte(signature), []byte(user.Token)) != 1 {
		return nil, errors.New("token signature is invalid")
	}
	return &auth.Claims{
		UserID:     user.ID,
		Username:   user.Username,
		Role:       user.Role,
		Permission: user.Permission,
	}, nil
}

func isUnsafeMethod(method string) bool {
	switch method {
	case fiber.MethodPost, fiber.MethodPut, fiber.MethodPatch, fiber.MethodDelete:
		return true
	default:
		return false
	}
}

func validCSRFToken(headerToken string, claimToken string) bool {
	return headerToken != "" &&
		claimToken != "" &&
		subtle.ConstantTimeCompare([]byte(headerToken), []byte(claimToken)) == 1
}

func (h Handler) requireAdmin(c *fiber.Ctx) error {
	claims := c.Locals("claims").(*auth.Claims)
	if claims.Role != 1 {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "需要管理员权限"})
	}
	return c.Next()
}

func (h Handler) canAccessJob(c *fiber.Ctx, jobID int64) (bool, error) {
	job, err := h.repo.GetJob(jobID)
	if err != nil {
		return false, err
	}
	return canAccessGroup(c.Locals("claims").(*auth.Claims), job.JobGroup), nil
}

func (h Handler) validExecutorToken(c *fiber.Ctx) bool {
	token := c.Get(protocol.ExecutorAccessTokenHeader)
	if token == "" {
		token = c.Get(protocol.ExecutorAccessTokenAltHeader)
	}
	return h.cfg.Executor.Token == "" || token == h.cfg.Executor.Token
}

func executorTokenFail(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"code": protocol.ReturnFailCode, "msg": "The access token is wrong."})
}

func canAccessGroup(claims *auth.Claims, groupID int64) bool {
	return claims.Role == 1 || permissionSet(claims.Permission)[groupID]
}

func allowedGroups(permission string) []int64 {
	set := permissionSet(permission)
	ids := make([]int64, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	return ids
}

func permissionSet(permission string) map[int64]bool {
	allowed := map[int64]bool{}
	for _, part := range strings.Split(permission, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err == nil && id > 0 {
			allowed[id] = true
		}
	}
	return allowed
}
