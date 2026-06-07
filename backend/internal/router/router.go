package router

import (
	"bufio"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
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
	cfg  config.Config
	repo *service.Repository
}

type rollingLogChunk struct {
	FromLineNum int    `json:"fromLineNum"`
	ToLineNum   int    `json:"toLineNum"`
	Content     string `json:"content"`
	End         bool   `json:"end"`
}

func New(app *fiber.App, cfg config.Config, repo *service.Repository) {
	h := Handler{cfg: cfg, repo: repo}
	app.Use(h.handleRepositoryErrors)
	app.Get("/healthz", h.health)
	app.Get("/readyz", h.ready)
	app.Post("/api/auth/login", h.login)
	app.Post("/api/auth/logout", h.requireAuth, h.logout)
	app.Post("/auth/doLogin", h.login)
	app.Post("/auth/logout", h.requireAuth, h.logout)

	executor := app.Group("/api/executor")
	executor.Post("/registry", h.registry)
	executor.Post("/callback", h.callback)
	executor.Post("/beat", h.beat)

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
	legacy.All("/chartInfo", h.reports)
	legacy.All("/jobgroup/pageList", h.groups)
	legacy.All("/jobgroup/loadById", h.loadGroupByRequestID)
	legacy.Post("/jobgroup/save", h.requireAdmin, h.saveGroup)
	legacy.Post("/jobgroup/update", h.requireAdmin, h.saveGroup)
	legacy.Post("/jobgroup/remove", h.requireAdmin, h.deleteGroupByRequestID)
	legacy.All("/jobinfo/pageList", h.jobs)
	legacy.Post("/jobinfo/add", h.saveJob)
	legacy.Post("/jobinfo/update", h.saveJob)
	legacy.Post("/jobinfo/remove", h.deleteJobByRequestID)
	legacy.Post("/jobinfo/start", h.startJobByRequestID)
	legacy.Post("/jobinfo/stop", h.stopJobByRequestID)
	legacy.Post("/jobinfo/trigger", h.triggerJobByRequestID)
	legacy.All("/jobinfo/nextTriggerTime", h.nextTriggerTime)
	legacy.All("/joblog/pageList", h.logs)
	legacy.All("/joblog/logDetailCat", h.rollingLogByRequestID)
	legacy.Post("/joblog/logKill", h.killLogByRequestID)
	legacy.Post("/joblog/clearLog", h.clearLog)
	legacy.All("/user/pageList", h.requireAdmin, h.users)
	legacy.All("/user/loadById", h.requireAdmin, h.loadUserByRequestID)
	legacy.Post("/user/add", h.requireAdmin, h.saveUser)
	legacy.Post("/user/update", h.requireAdmin, h.saveUser)
	legacy.Post("/user/remove", h.requireAdmin, h.deleteUserByRequestID)
	legacy.Post("/jobcode/save", h.saveGlueByRequestID)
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
	var req struct {
		Username string `json:"username" form:"username"`
		UserName string `json:"userName" form:"userName"`
		Password string `json:"password" form:"password"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	if req.Username == "" {
		req.Username = req.UserName
	}
	user, err := h.repo.FindUser(req.Username)
	if err == sql.ErrNoRows || (err == nil && !auth.VerifyPassword(user.Password, req.Password)) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"code": 401, "msg": "用户名或密码错误"})
	}
	if err != nil {
		return err
	}
	token, err := auth.IssueToken(*user, h.cfg.Security.JWTSecret)
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{Name: "go_job_token", Value: token, HTTPOnly: true, SameSite: "Lax"})
	claims, err := auth.ParseToken(token, h.cfg.Security.JWTSecret)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"token": token, "csrfToken": claims.CSRFToken, "user": user}})
}

func (h Handler) logout(c *fiber.Ctx) error {
	c.Cookie(&fiber.Cookie{Name: "go_job_token", Value: "", MaxAge: -1, HTTPOnly: true, SameSite: "Lax"})
	summary := "已退出登录"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{
		"success": true,
		"summary": summary,
	}, "content": summary, "msg": summary})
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
		{"key": "scheduler.enabled", "value": strconv.FormatBool(h.cfg.Scheduler.Enabled), "source": "runtime", "createdAt": nil, "updatedAt": nil},
		{"key": "scheduler.maxConcurrentTriggers", "value": strconv.Itoa(h.cfg.Scheduler.MaxConcurrentTriggers), "source": "runtime", "createdAt": nil, "updatedAt": nil},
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
	case "executor.token", "executor.registryTTLSeconds", "scheduler.enabled", "scheduler.maxConcurrentTriggers",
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
		total := len(rows)
		return c.JSON(dataTablesPage(rows, parsePageBounds(c, total), total))
	}
	return c.JSON(fiber.Map{"code": 200, "data": rows})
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
	return c.JSON(fiber.Map{"code": 200, "data": user, "content": user})
}

func (h Handler) saveUser(c *fiber.Ctx) error {
	var req struct {
		model.User
		Password string `json:"password"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	if req.ID == 0 && req.Password == "" {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "新增用户必须设置密码"})
	}
	summary := "用户已更新"
	if req.ID == 0 {
		summary = "用户已创建"
	}
	if err := h.repo.SaveUser(&req.User, req.Password); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "id": req.ID, "username": req.Username, "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) deleteUser(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	return h.deleteUserID(c, id)
}

func (h Handler) deleteUserByRequestID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	return h.deleteUserID(c, id)
}

func (h Handler) deleteUserID(c *fiber.Ctx, id int64) error {
	claims := c.Locals("claims").(*auth.Claims)
	if err := h.repo.DeleteUser(id, claims.Username); err != nil {
		if err == service.ErrDeleteCurrentUser {
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "不能删除当前登录用户"})
		}
		return err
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

func (h Handler) groups(c *fiber.Ctx) error {
	rows, err := h.repo.ListGroups()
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
	if c.Path() == "/jobgroup/pageList" {
		total := len(rows)
		return c.JSON(dataTablesPage(rows, parsePageBounds(c, total), total))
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

func (h Handler) saveGroup(c *fiber.Ctx) error {
	var group model.JobGroup
	if err := c.BodyParser(&group); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	summary := "执行器已更新"
	if group.ID == 0 {
		summary = "执行器已创建"
	}
	if err := h.repo.UpsertGroup(&group); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "id": group.ID, "appName": group.AppName, "title": group.Title, "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) deleteGroup(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	return h.deleteGroupID(c, id)
}

func (h Handler) deleteGroupByRequestID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	return h.deleteGroupID(c, id)
}

func (h Handler) deleteGroupID(c *fiber.Ctx, id int64) error {
	if err := h.repo.DeleteGroup(id); err != nil {
		if err == service.ErrDeleteGroupWithJobs {
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "当前执行器下仍有关联任务，不能删除"})
		}
		return err
	}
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
	if !canAccessGroup(c.Locals("claims").(*auth.Claims), id) {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无执行器权限"})
	}
	group, err := h.repo.GetGroup(id)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": group, "content": group})
}

func (h Handler) jobs(c *fiber.Ctx) error {
	rows, err := h.repo.ListJobs()
	if err != nil {
		return err
	}
	claims := c.Locals("claims").(*auth.Claims)
	if claims.Role != 1 {
		allowed := permissionSet(claims.Permission)
		filtered := rows[:0]
		for _, row := range rows {
			if allowed[row.JobGroup] {
				filtered = append(filtered, row)
			}
		}
		rows = filtered
	}
	rows = filterJobs(rows, parseJobListFilter(c))
	if c.Path() == "/jobinfo/pageList" {
		total := len(rows)
		return c.JSON(dataTablesPage(rows, parsePageBounds(c, total), total))
	}
	return c.JSON(fiber.Map{"code": 200, "data": rows})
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
	var job model.JobInfo
	if err := c.BodyParser(&job); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	normalizeJobDefaults(&job)
	scheduleType := strings.ToUpper(strings.TrimSpace(job.ScheduleType))
	scheduleConfRequired := scheduleType != "" && scheduleType != "NONE"
	if job.JobGroup == 0 || job.JobDesc == "" || job.Author == "" || job.ExecutorHandler == "" || (scheduleConfRequired && strings.TrimSpace(job.ScheduleConf) == "") {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "任务描述、执行器、负责人、调度配置和 JobHandler 必填"})
	}
	if !canAccessGroup(c.Locals("claims").(*auth.Claims), job.JobGroup) {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无执行器权限"})
	}
	summary := "任务已更新"
	if job.ID == 0 {
		summary = "任务已创建"
	}
	if err := h.repo.SaveJob(&job); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "id": job.ID, "summary": summary}, "content": summary, "msg": summary})
}

func normalizeJobDefaults(job *model.JobInfo) {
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

func (h Handler) deleteJob(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	return h.deleteJobID(c, id)
}

func (h Handler) deleteJobByRequestID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	return h.deleteJobID(c, id)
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
	return c.JSON(fiber.Map{"code": 200, "data": job, "content": job})
}

func (h Handler) getGlue(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if ok, err := h.canAccessJob(c, id); err != nil {
		return err
	} else if !ok {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无任务权限"})
	}
	glue, err := h.repo.LatestGlue(id)
	if err != nil {
		return err
	}
	if glue == nil {
		job, err := h.repo.GetJob(id)
		if err != nil {
			return err
		}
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

func (h Handler) saveGlue(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	return h.saveGlueID(c, id)
}

func (h Handler) saveGlueByRequestID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id", "jobId")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	return h.saveGlueID(c, id)
}

func (h Handler) saveGlueID(c *fiber.Ctx, id int64) error {
	if ok, err := h.canAccessJob(c, id); err != nil {
		return err
	} else if !ok {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无任务权限"})
	}
	var glue model.JobGlue
	if err := c.BodyParser(&glue); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	job, err := h.repo.GetJob(id)
	if err != nil {
		return err
	}
	glue.JobID = id
	if glue.GlueType == "" {
		glue.GlueType = job.GlueType
	}
	if glue.GlueRemark == "" {
		glue.GlueRemark = "manual save"
	}
	if err := h.repo.SaveGlue(glue); err != nil {
		return err
	}
	summary := "GLUE 已保存"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "id": id, "summary": summary, "title": glue.GlueType}, "content": summary, "msg": summary})
}

func (h Handler) startJob(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	return h.startJobID(c, id)
}

func (h Handler) startJobByRequestID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	return h.startJobID(c, id)
}

func (h Handler) startJobID(c *fiber.Ctx, id int64) error {
	if ok, err := h.canAccessJob(c, id); err != nil {
		return err
	} else if !ok {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无任务权限"})
	}
	if err := h.repo.SetJobTriggerStatus(id, 1); err != nil {
		return err
	}
	summary := "任务已启动"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"id": id, "status": "started", "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) stopJob(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	return h.stopJobID(c, id)
}

func (h Handler) stopJobByRequestID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	return h.stopJobID(c, id)
}

func (h Handler) stopJobID(c *fiber.Ctx, id int64) error {
	if ok, err := h.canAccessJob(c, id); err != nil {
		return err
	} else if !ok {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无任务权限"})
	}
	if err := h.repo.SetJobTriggerStatus(id, 0); err != nil {
		return err
	}
	summary := "任务已停止"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"id": id, "status": "stopped", "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) triggerJob(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	return h.triggerJobID(c, id)
}

func (h Handler) triggerJobByRequestID(c *fiber.Ctx) error {
	id, err := requestInt64(c, "id")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "id 必填"})
	}
	return h.triggerJobID(c, id)
}

func (h Handler) triggerJobID(c *fiber.Ctx, id int64) error {
	if ok, err := h.canAccessJob(c, id); err != nil {
		return err
	} else if !ok {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无任务权限"})
	}
	var request struct {
		ExecutorParam string `json:"executorParam"`
		AddressList   string `json:"addressList"`
	}
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&request); err != nil {
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
		}
	}
	result, err := trigger.NewRunner(h.cfg, h.repo).TriggerWithOptionsAsync(id, trigger.ManualTriggerOptions{
		ExecutorParam: request.ExecutorParam,
		AddressList:   request.AddressList,
	})
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"id": id, "logId": result.LogID, "logIds": result.LogIDs, "childLogIds": result.ChildLogIDs, "status": result.Status, "summary": result.Summary}, "content": result.Summary, "msg": result.Summary})
}

func (h Handler) nextTriggerTime(c *fiber.Ctx) error {
	scheduleType := strings.TrimSpace(firstRequestValue(c, "scheduleType"))
	scheduleConf := strings.TrimSpace(firstRequestValue(c, "scheduleConf"))
	times, err := scheduler.NextTriggerTimes(scheduleType, scheduleConf, time.Now(), 5)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "调度配置无效: " + err.Error()})
	}
	result := make([]string, 0, len(times))
	for _, item := range times {
		result = append(result, item.Format("2006-01-02 15:04:05"))
	}
	return c.JSON(fiber.Map{"code": 200, "data": result, "content": result})
}

func (h Handler) logs(c *fiber.Ctx) error {
	rows, err := h.repo.ListLogs()
	if err != nil {
		return err
	}
	claims := c.Locals("claims").(*auth.Claims)
	if claims.Role != 1 {
		allowed := permissionSet(claims.Permission)
		filtered := rows[:0]
		for _, row := range rows {
			if allowed[row.JobGroup] {
				filtered = append(filtered, row)
			}
		}
		rows = filtered
	}
	rows = filterLogs(rows, parseLogListFilter(c))
	if c.Path() == "/joblog/pageList" {
		total := len(rows)
		return c.JSON(dataTablesPage(rows, parsePageBounds(c, total), total))
	}
	return c.JSON(fiber.Map{"code": 200, "data": rows})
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

type pageBounds struct {
	Start  int
	Length int
}

type logListFilter struct {
	JobGroup      int64
	JobID         int64
	LogStatus     *int
	TriggerCode   *int
	HandleCode    *int
	HandlerSearch string
	TriggerStart  *time.Time
	TriggerEnd    *time.Time
}

func parseLogListFilter(c *fiber.Ctx) logListFilter {
	value := func(name string) string {
		if query := strings.TrimSpace(c.Query(name)); query != "" {
			return query
		}
		return strings.TrimSpace(c.FormValue(name))
	}
	filter := logListFilter{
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
	start, err := strconv.Atoi(firstRequestValue(c, "start"))
	if err != nil || start < 0 {
		start = 0
	}
	length, err := strconv.Atoi(firstRequestValue(c, "length"))
	if err != nil {
		length = 10
	}
	if length < 0 {
		length = total
	}
	return pageBounds{Start: start, Length: length}
}

func dataTablesPage[T any](rows []T, bounds pageBounds, total int) fiber.Map {
	return fiber.Map{
		"recordsTotal":    total,
		"recordsFiltered": total,
		"data":            paginateRows(rows, bounds),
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

func filterLogs(rows []model.JobLog, filter logListFilter) []model.JobLog {
	filtered := rows[:0]
	for _, row := range rows {
		if filter.JobGroup > 0 && row.JobGroup != filter.JobGroup {
			continue
		}
		if filter.JobID > 0 && row.JobID != filter.JobID {
			continue
		}
		if filter.LogStatus != nil && !matchesLogStatus(row, *filter.LogStatus) {
			continue
		}
		if filter.TriggerCode != nil && row.TriggerCode != *filter.TriggerCode {
			continue
		}
		if filter.HandleCode != nil && row.HandleCode != *filter.HandleCode {
			continue
		}
		if filter.HandlerSearch != "" && !strings.Contains(strings.ToLower(row.ExecutorHandler), strings.ToLower(filter.HandlerSearch)) {
			continue
		}
		if filter.TriggerStart != nil && (row.TriggerTime == nil || row.TriggerTime.Before(*filter.TriggerStart)) {
			continue
		}
		if filter.TriggerEnd != nil && (row.TriggerTime == nil || row.TriggerTime.After(*filter.TriggerEnd)) {
			continue
		}
		filtered = append(filtered, row)
	}
	return filtered
}

func matchesLogStatus(row model.JobLog, status int) bool {
	switch status {
	case 0:
		return true
	case 1:
		return row.HandleCode == 200
	case 2:
		return (row.TriggerCode != 0 && row.TriggerCode != 200) || (row.HandleCode != 0 && row.HandleCode != 200)
	case 3:
		return row.TriggerCode == 200 && row.HandleCode == 0
	default:
		return true
	}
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
	chunk, err := h.rollingLogChunk(id, requestLineNum(c))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"code":        200,
		"content":     chunk.Content,
		"fromLineNum": chunk.FromLineNum,
		"toLineNum":   chunk.ToLineNum,
		"end":         chunk.End,
	})
}

func (h Handler) rollingLogID(c *fiber.Ctx, id int64) error {
	chunk, err := h.rollingLogChunk(id, requestLineNum(c))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": chunk})
}

func requestLineNum(c *fiber.Ctx) int {
	fromLineNum, _ := strconv.Atoi(c.Query("fromLineNum", "1"))
	if fromLineNum < 1 {
		return 1
	}
	return fromLineNum
}

func (h Handler) rollingLogChunk(id int64, fromLineNum int) (rollingLogChunk, error) {
	logRow, err := h.repo.GetLog(id)
	if err != nil {
		return rollingLogChunk{}, err
	}
	isFinished := logRow.TriggerCode != 200 || logRow.HandleCode != 0
	if logRow.ExecutorAddress != "" {
		if remoteLog, err := h.executorLog(logRow, fromLineNum); err == nil && remoteLog.Code == 200 {
			return rollingLogChunk{
				FromLineNum: remoteLog.FromLineNum,
				ToLineNum:   remoteLog.ToLineNum,
				Content:     remoteLog.Content,
				End:         remoteLog.End,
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
	id, err := requestInt64(c, "id", "logId")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "logId 必填"})
	}
	logRow, err := h.repo.GetLog(id)
	if err != nil {
		return err
	}
	if !canAccessGroup(c.Locals("claims").(*auth.Claims), logRow.JobGroup) {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无执行器权限"})
	}
	if logRow.TriggerCode != 200 {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "仅已触发日志可终止"})
	}
	if strings.TrimSpace(logRow.ExecutorAddress) == "" {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "日志缺少执行器地址"})
	}
	ret, err := executorclient.ExecutorClient{
		BaseURL: logRow.ExecutorAddress,
		Token:   h.cfg.Executor.Token,
		Client:  &http.Client{Timeout: 5 * time.Second},
	}.Kill(protocol.KillParam{JobID: logRow.JobID, LogID: logRow.ID})
	if err != nil {
		return c.Status(502).JSON(fiber.Map{"code": 502, "msg": err.Error()})
	}
	if ret.Code != 200 {
		return c.Status(400).JSON(fiber.Map{"code": ret.Code, "msg": ret.Msg})
	}
	msg := "人工终止"
	if ret.Msg != "" {
		msg += ": " + ret.Msg
	}
	if err := h.repo.UpdateLogHandle(logRow.ID, 500, msg); err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"code": 200,
		"data": fiber.Map{
			"success": true,
			"summary": msg,
		},
		"content": msg,
		"msg":     msg,
	})
}

func (h Handler) clearLog(c *fiber.Ctx) error {
	jobGroup, err := requestInt64(c, "jobGroup")
	if err != nil {
		jobGroup = 0
	}
	jobID, err := requestInt64(c, "jobId")
	if err != nil {
		jobID = 0
	}
	clearType, err := requestInt64(c, "type")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "清理类型必填"})
	}
	if !canAccessGroup(c.Locals("claims").(*auth.Claims), jobGroup) {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "无执行器权限"})
	}
	affected, err := h.repo.ClearLogs(jobGroup, jobID, int(clearType))
	if err == sql.ErrNoRows {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "清理类型无效"})
	}
	if err != nil {
		return err
	}
	summary := fmt.Sprintf("已清理 %d 条日志", affected)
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
	logDateTim := int64(0)
	if logRow.TriggerTime != nil {
		logDateTim = logRow.TriggerTime.UnixMilli()
	}
	return executorclient.ExecutorClient{
		BaseURL: logRow.ExecutorAddress,
		Token:   h.cfg.Executor.Token,
		Client:  &http.Client{Timeout: 5 * time.Second},
	}.Log(protocol.LogParam{LogDateTim: logDateTim, LogDateTime: logDateTim, LogID: logRow.ID, FromLineNum: fromLineNum})
}

func (h Handler) reports(c *fiber.Ctx) error {
	overview, err := h.repo.ReportOverview()
	if err != nil {
		return err
	}
	if c.Path() == "/chartInfo" {
		return c.JSON(fiber.Map{"code": 200, "data": overview.Items, "content": overview.Items})
	}
	return c.JSON(fiber.Map{
		"code": 200,
		"data": overview.Items,
		"meta": fiber.Map{
			"summary": overview.Summary,
			"range":   overview.Range,
			"latest":  overview.Latest,
		},
	})
}

func (h Handler) alerts(c *fiber.Ctx) error {
	rows, err := h.repo.ListAlertHistory()
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": 200, "data": rows})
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
	for _, name := range names {
		if value := strings.TrimSpace(c.Params(name)); value != "" {
			if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 {
				return id, nil
			}
		}
		if value := strings.TrimSpace(c.Query(name)); value != "" {
			if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 {
				return id, nil
			}
		}
		if value := strings.TrimSpace(c.FormValue(name)); value != "" {
			if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 {
				return id, nil
			}
		}
	}
	var body map[string]interface{}
	if err := c.BodyParser(&body); err == nil {
		for _, name := range names {
			if value, ok := body[name]; ok {
				switch typed := value.(type) {
				case float64:
					if typed > 0 {
						return int64(typed), nil
					}
				case string:
					if id, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64); err == nil && id > 0 {
						return id, nil
					}
				}
			}
		}
	}
	return 0, strconv.ErrSyntax
}

func (h Handler) registry(c *fiber.Ctx) error {
	if !h.validExecutorToken(c) {
		return c.Status(401).JSON(fiber.Map{"code": 401, "msg": "执行器鉴权失败"})
	}
	var req struct {
		RegistryGroup string `json:"registryGroup"`
		RegistryKey   string `json:"registryKey"`
		RegistryValue string `json:"registryValue"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	if req.RegistryGroup != "" && !strings.EqualFold(strings.TrimSpace(req.RegistryGroup), "EXECUTOR") {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "仅支持 EXECUTOR 注册组"})
	}
	if err := h.repo.RegisterExecutor(req.RegistryKey, req.RegistryValue); err != nil {
		return err
	}
	summary := "success"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) callback(c *fiber.Ctx) error {
	if !h.validExecutorToken(c) {
		return c.Status(401).JSON(fiber.Map{"code": 401, "msg": "执行器鉴权失败"})
	}
	var req []protocol.HandleCallbackParam
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "请求格式错误"})
	}
	if len(req) == 0 {
		return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "回调列表不能为空"})
	}
	for _, item := range req {
		if item.LogID <= 0 {
			return c.Status(400).JSON(fiber.Map{"code": 400, "msg": "logId 必须大于 0"})
		}
		if err := h.repo.UpdateLogHandle(item.LogID, item.HandleCode, item.HandleMsg); err != nil {
			return err
		}
	}
	summary := "success"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "summary": summary, "count": len(req)}, "content": summary, "msg": summary})
}

func (h Handler) beat(c *fiber.Ctx) error {
	if !h.validExecutorToken(c) {
		return c.Status(401).JSON(fiber.Map{"code": 401, "msg": "执行器鉴权失败"})
	}
	summary := "success"
	return c.JSON(fiber.Map{"code": 200, "data": fiber.Map{"success": true, "summary": summary}, "content": summary, "msg": summary})
}

func (h Handler) requireAuth(c *fiber.Ctx) error {
	token := strings.TrimPrefix(c.Get("Authorization"), "Bearer ")
	if token == "" {
		token = c.Cookies("go_job_token")
	}
	if token == "" {
		token = strings.TrimSpace(c.Query("token"))
	}
	if token == "" {
		return c.Status(401).JSON(fiber.Map{"code": 401, "msg": "未登录或会话已过期"})
	}
	claims, err := auth.ParseToken(token, h.cfg.Security.JWTSecret)
	if err != nil {
		return c.Status(401).JSON(fiber.Map{"code": 401, "msg": "未登录或会话已过期"})
	}
	c.Locals("claims", claims)
	if isUnsafeMethod(c.Method()) && !validCSRFToken(c.Get("X-CSRF-Token"), claims.CSRFToken) {
		return c.Status(403).JSON(fiber.Map{"code": 403, "msg": "CSRF 校验失败"})
	}
	return c.Next()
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
	token := c.Get("XXL-JOB-ACCESS-TOKEN")
	if token == "" {
		token = c.Get("X-Executor-Token")
	}
	return h.cfg.Executor.Token == "" || token == h.cfg.Executor.Token
}

func canAccessGroup(claims *auth.Claims, groupID int64) bool {
	return claims.Role == 1 || permissionSet(claims.Permission)[groupID]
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
