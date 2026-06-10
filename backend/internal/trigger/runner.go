package trigger

import (
	"bytes"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"math/rand"
	"net/http"
	"net/smtp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/qingfang/go-job/backend/internal/config"
	"github.com/qingfang/go-job/backend/internal/model"
	"github.com/qingfang/go-job/backend/internal/service"
	executorclient "github.com/qingfang/go-job/backend/pkg/client"
	"github.com/qingfang/go-job/backend/pkg/protocol"
)

const (
	maxChildDepth                = 4
	consistentHashVirtualNodeNum = 100
	routeStateTTL                = 24 * time.Hour
	AlarmStatusNoAlarm           = 1
	AlarmStatusSuccess           = 2
	AlarmStatusFailed            = 3
)

var (
	routeRandMu sync.Mutex
	routeRand   = rand.New(rand.NewSource(time.Now().UnixNano()))

	roundRouteState = struct {
		sync.Mutex
		counts     map[int64]int
		validUntil time.Time
	}{
		counts: map[int64]int{},
	}

	lfuRouteState = struct {
		sync.Mutex
		items      map[int64]map[string]int
		validUntil time.Time
	}{
		items: map[int64]map[string]int{},
	}

	lruRouteState = struct {
		sync.Mutex
		items      map[int64][]string
		validUntil time.Time
	}{
		items: map[int64][]string{},
	}
)

type TriggerType string

const (
	TriggerTypeCron    TriggerType = "CRON"
	TriggerTypeManual  TriggerType = "MANUAL"
	TriggerTypeRetry   TriggerType = "RETRY"
	TriggerTypeParent  TriggerType = "PARENT"
	TriggerTypeAPI     TriggerType = "API"
	TriggerTypeMisfire TriggerType = "MISFIRE"
)

type Runner struct {
	cfg        config.Config
	repo       *service.Repository
	dispatcher *Dispatcher
}

type ManualTriggerOptions struct {
	ExecutorParam        string
	ExecutorParamPresent bool
	AddressList          string
}

type Result struct {
	Status      string
	LogID       int64
	LogIDs      []int64
	ChildLogIDs []int64
	Summary     string
}

type pendingExecution struct {
	job            model.JobInfo
	logRow         *model.JobLog
	broadcastIndex int
	broadcastTotal int
	triggerType    TriggerType
	route          routeSelection
	registryList   []string
	addressType    int
}

type routeSelection struct {
	addresses []string
	message   string
}

type AlertPayload struct {
	JobID           int64    `json:"jobId"`
	JobDesc         string   `json:"jobDesc"`
	LogID           int64    `json:"logId"`
	ExecutorAddress string   `json:"executorAddress"`
	AlarmEmails     []string `json:"alarmEmails"`
	HandleCode      int      `json:"handleCode"`
	HandleMsg       string   `json:"handleMsg"`
	TriggerTime     string   `json:"triggerTime,omitempty"`
}

func NewRunner(cfg config.Config, repo *service.Repository) Runner {
	return Runner{cfg: cfg, repo: repo}
}

func NewRunnerWithDispatcher(cfg config.Config, repo *service.Repository, dispatcher *Dispatcher) Runner {
	return Runner{cfg: cfg, repo: repo, dispatcher: dispatcher}
}

func (r Runner) Trigger(jobID int64) (Result, error) {
	return r.TriggerWithType(jobID, TriggerTypeCron)
}

func (r Runner) TriggerWithType(jobID int64, triggerType TriggerType) (Result, error) {
	return r.trigger(jobID, 0, ManualTriggerOptions{}, triggerType)
}

func (r Runner) TriggerWithOptions(jobID int64, options ManualTriggerOptions) (Result, error) {
	return r.trigger(jobID, 0, options, TriggerTypeManual)
}

func (r Runner) TriggerWithOptionsAsync(jobID int64, options ManualTriggerOptions) (Result, error) {
	return r.TriggerWithOptionsAsyncType(jobID, options, TriggerTypeManual)
}

func (r Runner) TriggerWithOptionsAsyncType(jobID int64, options ManualTriggerOptions, triggerType TriggerType) (Result, error) {
	job, err := r.repo.GetJob(jobID)
	if err != nil {
		return Result{}, err
	}
	if options.ExecutorParamPresent {
		job.ExecutorParam = options.ExecutorParam
	}
	group, err := r.repo.GetGroupStored(job.JobGroup)
	if err != nil {
		return Result{}, err
	}
	addresses, err := r.repo.ExecutorAddresses(job.JobGroup)
	if err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(options.AddressList) != "" {
		addresses = normalizeAddressList(options.AddressList)
		group.AddressType = 1
		group.AddressList = strings.TrimSpace(options.AddressList)
		group.RegistryList = strings.Join(addresses, ",")
	}
	route := r.selectAddressResult(*job, addresses)
	if len(route.addresses) == 0 {
		logRow, err := r.repo.CreateTriggerLogWithAddress(*job, "", initialTriggerMessage(triggerType))
		if err != nil {
			return Result{}, err
		}
		result := Result{Status: "no_executor", LogID: logRow.ID, LogIDs: []int64{logRow.ID}, Summary: "未找到可用执行器地址"}
		msg := r.formatTriggerMsg(*job, logRow, triggerType, group.AddressType, addresses, route.message, "", 0, 1, protocol.ReturnFailCode, "Address Router Fail.")
		if err := r.repo.UpdateLogTrigger(logRow.ID, protocol.ReturnFailCode, msg); err != nil {
			return result, err
		}
		return result, nil
	}

	result := Result{Status: "triggered"}
	pending := make([]pendingExecution, 0, len(route.addresses))
	for index, address := range route.addresses {
		logRow, err := r.repo.CreateTriggerLogWithAddressAndShard(*job, address, initialTriggerMessageForShard(triggerType, index, len(route.addresses)), shardingParamFor(*job, index, len(route.addresses)), job.ExecutorFailRetryCount)
		if err != nil {
			return result, err
		}
		if result.LogID == 0 {
			result.LogID = logRow.ID
		}
		result.LogIDs = append(result.LogIDs, logRow.ID)
		pending = append(pending, pendingExecution{
			job:            *job,
			logRow:         logRow,
			broadcastIndex: index,
			broadcastTotal: len(route.addresses),
			triggerType:    triggerType,
			route:          route,
			registryList:   addresses,
			addressType:    group.AddressType,
		})
	}
	r.dispatchPendingExecutions(pending)
	return result, nil
}

func (r Runner) RetryFromLog(logRow model.JobLog) (Result, error) {
	job, err := r.repo.GetJob(logRow.JobID)
	if err != nil {
		return Result{}, err
	}
	job.ExecutorParam = logRow.ExecutorParam
	if logRow.ExecutorFailRetryCount > 0 {
		job.ExecutorFailRetryCount = logRow.ExecutorFailRetryCount - 1
	} else {
		job.ExecutorFailRetryCount = 0
	}
	group, err := r.repo.GetGroupStored(job.JobGroup)
	if err != nil {
		return Result{}, err
	}
	addresses, err := r.repo.ExecutorAddresses(job.JobGroup)
	if err != nil {
		return Result{}, err
	}
	address := ""
	broadcastIndex, broadcastTotal := parseShardingParam(logRow.ExecutorShardingParam)
	route := routeSelection{addresses: []string{}, message: ""}
	if broadcastTotal > 0 {
		if broadcastIndex >= 0 && broadcastIndex < len(addresses) {
			address = addresses[broadcastIndex]
		} else {
			address = logRow.ExecutorAddress
		}
		if strings.TrimSpace(address) != "" {
			route.addresses = []string{address}
		}
	} else {
		route = r.selectAddressResult(*job, addresses)
		if len(route.addresses) > 0 {
			address = route.addresses[0]
		} else {
			address = logRow.ExecutorAddress
		}
		broadcastIndex = 0
		broadcastTotal = 1
	}
	triggerMsg := fmt.Sprintf("失败重试触发已创建，来源日志 #%d", logRow.ID)
	retryLog, err := r.repo.CreateTriggerLogWithAddressAndShard(*job, address, triggerMsg, logRow.ExecutorShardingParam, job.ExecutorFailRetryCount)
	if err != nil {
		return Result{}, err
	}
	result := Result{Status: "triggered", LogID: retryLog.ID, LogIDs: []int64{retryLog.ID}, Summary: triggerMsg}
	if strings.TrimSpace(address) == "" {
		msg := "未找到可用执行器地址"
		triggerMsg := r.formatTriggerMsg(*job, retryLog, TriggerTypeRetry, group.AddressType, addresses, route.message, "", broadcastIndex, broadcastTotal, protocol.ReturnFailCode, "Address Router Fail.")
		if err := r.repo.UpdateLogTrigger(retryLog.ID, protocol.ReturnFailCode, triggerMsg); err != nil {
			return result, err
		}
		result.Status = "no_executor"
		result.Summary = msg
		return result, nil
	}
	pending := pendingExecution{
		job:            *job,
		logRow:         retryLog,
		broadcastIndex: broadcastIndex,
		broadcastTotal: broadcastTotal,
		triggerType:    TriggerTypeRetry,
		route:          route,
		addressType:    group.AddressType,
		registryList:   addresses,
	}
	if r.dispatcher != nil {
		r.dispatchPendingExecutions([]pendingExecution{pending})
		result.Status = "triggered"
		result.Summary = triggerMsg
		return result, nil
	}
	status, code, msg := r.runPendingExecution(pending)
	if code != protocol.ReturnSuccessCode {
		result.Status = "failed"
		result.Summary = msg
		return result, nil
	}
	result.Status = status
	result.Summary = msg
	return result, nil
}

func (r Runner) ProcessFailedLog(logRow model.JobLog) int {
	job, err := r.repo.GetJob(logRow.JobID)
	if err != nil || job == nil {
		return AlarmStatusNoAlarm
	}
	if logRow.ExecutorFailRetryCount > 0 {
		retryResult, retryErr := r.RetryFromLog(logRow)
		retryMsg := failedLogRetryMessage(retryResult.LogID, retryErr)
		_ = r.repo.UpdateLogTrigger(logRow.ID, logRow.TriggerCode, appendLogMessage(logRow.TriggerMsg, retryMsg))
	}
	if len(splitAlarmEmails(job.AlarmEmail)) == 0 || !r.hasAlertTarget() {
		return AlarmStatusNoAlarm
	}
	code, msg := failedLogCodeAndMessage(logRow)
	if r.sendFailureAlert(*job, &logRow, code, msg) {
		return AlarmStatusSuccess
	}
	return AlarmStatusFailed
}

func failedLogCodeAndMessage(logRow model.JobLog) (int, string) {
	if logRow.HandleCode != 0 && logRow.HandleCode != protocol.ReturnSuccessCode {
		return logRow.HandleCode, logRow.HandleMsg
	}
	if logRow.TriggerCode != 0 && logRow.TriggerCode != protocol.ReturnSuccessCode {
		return logRow.TriggerCode, logRow.TriggerMsg
	}
	return protocol.ReturnFailCode, appendLogMessage(logRow.TriggerMsg, logRow.HandleMsg)
}

func failedLogRetryMessage(logID int64, err error) string {
	if err != nil {
		return fmt.Sprintf(`<br><br><span style="color:#F39C12;" > >>>>>>>>>>>失败重试触发<<<<<<<<<<< </span><br>重试触发失败: %s`, html.EscapeString(err.Error()))
	}
	if logID > 0 {
		return fmt.Sprintf(`<br><br><span style="color:#F39C12;" > >>>>>>>>>>>失败重试触发<<<<<<<<<<< </span><br>已创建重试日志 #%d`, logID)
	}
	return `<br><br><span style="color:#F39C12;" > >>>>>>>>>>>失败重试触发<<<<<<<<<<< </span><br>已提交失败重试`
}

func appendLogMessage(existing string, extra string) string {
	existing = strings.TrimSpace(existing)
	extra = strings.TrimSpace(extra)
	if existing == "" {
		return extra
	}
	if extra == "" {
		return existing
	}
	return existing + "<br>" + extra
}

func (r Runner) trigger(jobID int64, depth int, options ManualTriggerOptions, triggerType TriggerType) (Result, error) {
	job, err := r.repo.GetJob(jobID)
	if err != nil {
		return Result{}, err
	}
	if options.ExecutorParamPresent {
		job.ExecutorParam = options.ExecutorParam
	}
	group, err := r.repo.GetGroupStored(job.JobGroup)
	if err != nil {
		return Result{}, err
	}
	addresses, err := r.repo.ExecutorAddresses(job.JobGroup)
	if err != nil {
		return Result{}, err
	}
	if depth == 0 && strings.TrimSpace(options.AddressList) != "" {
		addresses = normalizeAddressList(options.AddressList)
		group.AddressType = 1
		group.AddressList = strings.TrimSpace(options.AddressList)
		group.RegistryList = strings.Join(addresses, ",")
	}
	route := r.selectAddressResult(*job, addresses)
	if len(route.addresses) == 0 {
		logRow, err := r.repo.CreateTriggerLogWithAddress(*job, "", initialTriggerMessage(triggerType))
		if err != nil {
			return Result{}, err
		}
		result := Result{Status: "no_executor", LogID: logRow.ID, LogIDs: []int64{logRow.ID}, Summary: "未找到可用执行器地址"}
		msg := r.formatTriggerMsg(*job, logRow, triggerType, group.AddressType, addresses, route.message, "", 0, 1, protocol.ReturnFailCode, "Address Router Fail.")
		if err := r.repo.UpdateLogTrigger(logRow.ID, protocol.ReturnFailCode, msg); err != nil {
			return result, err
		}
		return result, nil
	}

	result := Result{Status: "triggered"}
	allSubmitted := true
	messages := make([]string, 0, len(route.addresses))
	for index, address := range route.addresses {
		logRow, err := r.repo.CreateTriggerLogWithAddressAndShard(*job, address, initialTriggerMessageForShard(triggerType, index, len(route.addresses)), shardingParamFor(*job, index, len(route.addresses)), job.ExecutorFailRetryCount)
		if err != nil {
			return result, err
		}
		if result.LogID == 0 {
			result.LogID = logRow.ID
		}
		result.LogIDs = append(result.LogIDs, logRow.ID)
		status, code, msg := r.runPendingExecution(pendingExecution{
			job:            *job,
			logRow:         logRow,
			broadcastIndex: index,
			broadcastTotal: len(route.addresses),
			triggerType:    triggerType,
			route:          route,
			registryList:   addresses,
			addressType:    group.AddressType,
		})
		if code != protocol.ReturnSuccessCode {
			allSubmitted = false
		}
		messages = append(messages, fmt.Sprintf("%s: %s", address, status))
	}
	if !allSubmitted {
		result.Status = "failed"
		result.Summary = formatTriggerSummary(messages)
		return result, nil
	}
	result.Status = "triggered"
	if len(messages) > 1 {
		broadcastSummary := formatBroadcastSummary(messages)
		result.Summary = broadcastSummary
	}
	return result, nil
}

func (r Runner) finishPendingExecutions(pending []pendingExecution) {
	if len(pending) == 0 {
		return
	}
	allSubmitted := true
	messages := make([]string, 0, len(pending))
	for _, item := range pending {
		status, code, _ := r.runPendingExecution(item)
		if code != protocol.ReturnSuccessCode {
			allSubmitted = false
		}
		messages = append(messages, fmt.Sprintf("%s: %s", item.logRow.ExecutorAddress, status))
	}
	if len(pending) <= 1 || !allSubmitted {
		return
	}
}

func (r Runner) dispatchPendingExecutions(pending []pendingExecution) {
	if len(pending) == 0 {
		return
	}
	if r.dispatcher == nil {
		go r.finishPendingExecutions(pending)
		return
	}
	for _, item := range pending {
		item := item
		r.dispatcher.Dispatch(item.job.ID, func() {
			r.finishPendingExecutions([]pendingExecution{item})
		})
	}
}

func (r Runner) runPendingExecution(item pendingExecution) (string, int, string) {
	status, code, runMsg := r.runExecutor(&item.job, item.logRow, item.broadcastIndex, item.broadcastTotal)
	msg := r.formatTriggerMsg(item.job, item.logRow, item.triggerType, item.addressType, item.registryList, item.route.message, item.logRow.ExecutorAddress, item.broadcastIndex, item.broadcastTotal, code, runMsg)
	if err := r.repo.UpdateLogTrigger(item.logRow.ID, code, msg); err != nil {
		return "failed", protocol.ReturnFailCode, err.Error()
	}
	return status, code, msg
}

func formatChildTriggerSummary(childIDs []int64, childLogIDs []int64) string {
	lines := []string{"子任务触发结果:"}
	for index, childJobID := range childIDs {
		var childLogID int64
		if index < len(childLogIDs) {
			childLogID = childLogIDs[index]
		}
		if childLogID > 0 {
			lines = append(lines, fmt.Sprintf("%d. 子任务 #%d 已触发，日志 #%d", index+1, childJobID, childLogID))
			continue
		}
		lines = append(lines, fmt.Sprintf("%d. 子任务 #%d 已触发", index+1, childJobID))
	}
	return strings.Join(lines, "\n")
}

func formatBroadcastSummary(messages []string) string {
	lines := []string{"广播分片结果:"}
	for index, message := range messages {
		lines = append(lines, fmt.Sprintf("%d. %s", index+1, message))
	}
	return strings.Join(lines, "\n")
}

func formatTriggerSummary(messages []string) string {
	lines := []string{"触发执行结果:"}
	for index, message := range messages {
		lines = append(lines, fmt.Sprintf("%d. %s", index+1, message))
	}
	return strings.Join(lines, "\n")
}

func initialTriggerMessage(triggerType TriggerType) string {
	return triggerTypeTitle(triggerType) + "已创建"
}

func initialTriggerMessageForShard(triggerType TriggerType, index int, total int) string {
	if total <= 1 {
		return initialTriggerMessage(triggerType)
	}
	return fmt.Sprintf("%s已创建 %d/%d", triggerTypeTitle(triggerType), index+1, total)
}

func (r Runner) formatTriggerMsg(job model.JobInfo, logRow *model.JobLog, triggerType TriggerType, addressType int, registryAddresses []string, routeMsg string, address string, broadcastIndex int, broadcastTotal int, triggerCode int, runMsg string) string {
	if broadcastTotal < 1 {
		broadcastTotal = 1
	}
	shardingParam := shardingParamFor(job, broadcastIndex, broadcastTotal)
	adminAddress := strings.TrimSpace(r.cfg.HTTP.Addr)
	if adminAddress == "" {
		adminAddress = "local"
	}
	var b strings.Builder
	b.WriteString("任务触发类型：")
	b.WriteString(triggerTypeTitle(triggerType))
	b.WriteString("<br>调度机器：")
	b.WriteString(adminAddress)
	b.WriteString("<br>注册方式：")
	if addressType == 0 {
		b.WriteString("自动注册")
	} else {
		b.WriteString("手动录入")
	}
	b.WriteString("<br>执行器地址列表：")
	b.WriteString(formatAddressList(registryAddresses))
	b.WriteString("<br>路由策略：")
	b.WriteString(routeStrategyTitle(job.ExecutorRouteStrategy))
	if shardingParam != "" {
		b.WriteString("(")
		b.WriteString(shardingParam)
		b.WriteString(")")
	}
	b.WriteString("<br>阻塞处理策略：")
	b.WriteString(blockStrategyTitle(job.ExecutorBlockStrategy))
	b.WriteString("<br>任务超时时间：")
	b.WriteString(strconv.Itoa(job.ExecutorTimeout))
	b.WriteString("<br>失败重试次数：")
	b.WriteString(strconv.Itoa(job.ExecutorFailRetryCount))
	if strings.TrimSpace(routeMsg) != "" {
		b.WriteString("<br>路由诊断：")
		b.WriteString(routeMsg)
	}
	b.WriteString(`<br><br><span style="color:#00c0ef;" > >>>>>>>>>>>触发调度<<<<<<<<<<< </span><br>`)
	b.WriteString("<br>执行器地址：")
	if strings.TrimSpace(address) != "" {
		b.WriteString(address)
	} else if strings.TrimSpace(routeMsg) != "" {
		b.WriteString("address route fail, ")
		b.WriteString(routeMsg)
	} else {
		b.WriteString("address route fail.")
	}
	if strings.TrimSpace(job.ExecutorHandler) != "" {
		b.WriteString("<br>JobHandler：")
		b.WriteString(job.ExecutorHandler)
	}
	b.WriteString("<br>任务参数：")
	b.WriteString(job.ExecutorParam)
	b.WriteString("<br>调度备注：")
	if triggerCode == protocol.ReturnSuccessCode {
		b.WriteString("success")
	} else if strings.TrimSpace(runMsg) != "" {
		b.WriteString("error, ")
		b.WriteString(runMsg)
	} else {
		b.WriteString("fail")
	}
	_ = logRow
	return b.String()
}

func triggerTypeTitle(triggerType TriggerType) string {
	switch triggerType {
	case TriggerTypeManual:
		return "手动触发"
	case TriggerTypeRetry:
		return "失败重试触发"
	case TriggerTypeParent:
		return "父任务触发"
	case TriggerTypeAPI:
		return "API触发"
	case TriggerTypeMisfire:
		return "调度过期补偿"
	default:
		return "Cron触发"
	}
}

func routeStrategyTitle(strategy string) string {
	switch strings.ToUpper(strings.TrimSpace(strategy)) {
	case "LAST":
		return "最后一个"
	case "ROUND":
		return "轮询"
	case "RANDOM":
		return "随机"
	case "CONSISTENT_HASH":
		return "一致性HASH"
	case "LEAST_FREQUENTLY_USED":
		return "最不经常使用"
	case "LEAST_RECENTLY_USED":
		return "最近最久未使用"
	case "FAILOVER":
		return "故障转移"
	case "BUSYOVER":
		return "忙碌转移"
	case "SHARDING_BROADCAST":
		return "分片广播"
	default:
		return "第一个"
	}
}

func blockStrategyTitle(strategy string) string {
	switch strings.ToUpper(strings.TrimSpace(strategy)) {
	case "DISCARD_LATER":
		return "Discard Later"
	case "COVER_EARLY":
		return "Cover Early"
	default:
		return "Serial execution"
	}
}

func formatAddressList(addresses []string) string {
	if len(addresses) == 0 {
		return "[]"
	}
	return "[" + strings.Join(addresses, ", ") + "]"
}

func (r Runner) sendFailureAlert(job model.JobInfo, logRow *model.JobLog, code int, msg string) bool {
	recipients := splitAlarmEmails(job.AlarmEmail)
	if len(recipients) == 0 {
		return false
	}
	payload := AlertPayload{
		JobID:           job.ID,
		JobDesc:         job.JobDesc,
		LogID:           logRow.ID,
		ExecutorAddress: logRow.ExecutorAddress,
		AlarmEmails:     recipients,
		HandleCode:      code,
		HandleMsg:       msg,
	}
	if logRow.TriggerTime != nil {
		payload.TriggerTime = logRow.TriggerTime.Format(time.RFC3339)
	}
	attempted := false
	delivered := true
	if r.cfg.Alert.WebhookURL != "" {
		attempted = true
		delivered = r.retryAlertDelivery(func() error {
			return r.sendWebhookAlert(payload)
		}) && delivered
	}
	if r.cfg.Alert.DingTalkWebhookURL != "" {
		attempted = true
		delivered = r.retryAlertDelivery(func() error {
			return r.sendChannelWebhookAlert("dingtalk", r.cfg.Alert.DingTalkWebhookURL, payload)
		}) && delivered
	}
	if r.cfg.Alert.WeComWebhookURL != "" {
		attempted = true
		delivered = r.retryAlertDelivery(func() error {
			return r.sendChannelWebhookAlert("wecom", r.cfg.Alert.WeComWebhookURL, payload)
		}) && delivered
	}
	if r.cfg.Alert.SMTPHost != "" && r.cfg.Alert.SMTPFrom != "" {
		attempted = true
		delivered = r.retryAlertDelivery(func() error {
			return r.sendSMTPAlert(payload)
		}) && delivered
	}
	return attempted && delivered
}

func (r Runner) retryAlertDelivery(send func() error) bool {
	var err error
	for attempt := 0; attempt < r.cfg.Alert.DeliveryAttempts(); attempt++ {
		if err = send(); err == nil {
			return true
		}
	}
	return false
}

func (r Runner) hasAlertTarget() bool {
	return r.cfg.Alert.WebhookURL != "" ||
		r.cfg.Alert.DingTalkWebhookURL != "" ||
		r.cfg.Alert.WeComWebhookURL != "" ||
		(r.cfg.Alert.SMTPHost != "" && r.cfg.Alert.SMTPFrom != "")
}

func (r Runner) sendWebhookAlert(payload AlertPayload) error {
	return r.sendChannelWebhookAlert("webhook", r.cfg.Alert.WebhookURL, payload)
}

func (r Runner) sendChannelWebhookAlert(channel string, webhookURL string, payload AlertPayload) error {
	if webhookURL == "" {
		return nil
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, webhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		_ = r.repo.CreateAlertHistory(model.AlertHistory{
			Channel:         channel,
			Target:          webhookURL,
			JobID:           payload.JobID,
			JobDesc:         payload.JobDesc,
			LogID:           payload.LogID,
			ExecutorAddress: payload.ExecutorAddress,
			HandleCode:      payload.HandleCode,
			HandleMsg:       payload.HandleMsg,
			Status:          "failed",
			ResponseBody:    err.Error(),
		})
		return err
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = r.repo.CreateAlertHistory(model.AlertHistory{
			Channel:         channel,
			Target:          webhookURL,
			JobID:           payload.JobID,
			JobDesc:         payload.JobDesc,
			LogID:           payload.LogID,
			ExecutorAddress: payload.ExecutorAddress,
			HandleCode:      payload.HandleCode,
			HandleMsg:       payload.HandleMsg,
			Status:          "failed",
			ResponseBody:    string(responseBody),
		})
		return fmt.Errorf("alert webhook returned status %d", resp.StatusCode)
	}
	_ = r.repo.CreateAlertHistory(model.AlertHistory{
		Channel:         channel,
		Target:          webhookURL,
		JobID:           payload.JobID,
		JobDesc:         payload.JobDesc,
		LogID:           payload.LogID,
		ExecutorAddress: payload.ExecutorAddress,
		HandleCode:      payload.HandleCode,
		HandleMsg:       payload.HandleMsg,
		Status:          "sent",
		ResponseBody:    string(responseBody),
	})
	return nil
}

func (r Runner) sendSMTPAlert(payload AlertPayload) error {
	if r.cfg.Alert.SMTPHost == "" || r.cfg.Alert.SMTPFrom == "" || len(payload.AlarmEmails) == 0 {
		return nil
	}
	addr := fmt.Sprintf("%s:%d", r.cfg.Alert.SMTPHost, r.cfg.Alert.SMTPPort)
	var auth smtp.Auth
	if r.cfg.Alert.SMTPUsername != "" {
		auth = smtp.PlainAuth("", r.cfg.Alert.SMTPUsername, r.cfg.Alert.SMTPPassword, r.cfg.Alert.SMTPHost)
	}
	err := smtp.SendMail(addr, auth, r.cfg.Alert.SMTPFrom, payload.AlarmEmails, []byte(alertMailMessage(r.cfg.Alert.SMTPFrom, payload)))
	status := "sent"
	response := ""
	if err != nil {
		status = "failed"
		response = err.Error()
	}
	_ = r.repo.CreateAlertHistory(model.AlertHistory{
		Channel:         "smtp",
		Target:          strings.Join(payload.AlarmEmails, ","),
		JobID:           payload.JobID,
		JobDesc:         payload.JobDesc,
		LogID:           payload.LogID,
		ExecutorAddress: payload.ExecutorAddress,
		HandleCode:      payload.HandleCode,
		HandleMsg:       payload.HandleMsg,
		Status:          status,
		ResponseBody:    response,
	})
	return err
}

func alertMailMessage(from string, payload AlertPayload) string {
	subject := fmt.Sprintf("Go Job alert: %s failed", payload.JobDesc)
	body := alertMailHTML(payload)
	return strings.Join([]string{
		"From: " + from,
		"To: " + strings.Join(payload.AlarmEmails, ", "),
		"Subject: " + subject,
		"MIME-Version: 1.0",
		"Content-Type: text/html; charset=UTF-8",
		"",
		body,
	}, "\r\n")
}

func alertMailHTML(payload AlertPayload) string {
	rows := []struct {
		label string
		value string
	}{
		{"JobID", strconv.FormatInt(payload.JobID, 10)},
		{"任务描述", payload.JobDesc},
		{"LogID", strconv.FormatInt(payload.LogID, 10)},
		{"执行器地址", payload.ExecutorAddress},
		{"HandleCode", strconv.Itoa(payload.HandleCode)},
		{"HandleMsg", payload.HandleMsg},
		{"TriggerTime", payload.TriggerTime},
	}
	var b strings.Builder
	b.WriteString("<!doctype html><html><body>")
	b.WriteString("<h2>任务执行失败</h2>")
	b.WriteString(`<table border="1" cellpadding="6" cellspacing="0">`)
	for _, row := range rows {
		b.WriteString("<tr><th align=\"left\">")
		b.WriteString(html.EscapeString(row.label))
		b.WriteString("</th><td>")
		b.WriteString(html.EscapeString(row.value))
		b.WriteString("</td></tr>")
	}
	b.WriteString("</table>")
	b.WriteString("</body></html>")
	return b.String()
}

func (r Runner) SendTestAlert(channel string, target string) error {
	payload := AlertPayload{
		JobID:           0,
		JobDesc:         "system test alert",
		LogID:           0,
		ExecutorAddress: "manual-test",
		AlarmEmails:     splitAlarmEmails(target),
		HandleCode:      500,
		HandleMsg:       "manual test alert",
		TriggerTime:     time.Now().Format(time.RFC3339),
	}
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case "smtp", "email", "mail":
		return r.sendSMTPAlert(payload)
	case "dingtalk":
		webhookURL := strings.TrimSpace(target)
		if webhookURL == "" {
			webhookURL = r.cfg.Alert.DingTalkWebhookURL
		}
		return r.sendChannelWebhookAlert("dingtalk", webhookURL, payload)
	case "wecom":
		webhookURL := strings.TrimSpace(target)
		if webhookURL == "" {
			webhookURL = r.cfg.Alert.WeComWebhookURL
		}
		return r.sendChannelWebhookAlert("wecom", webhookURL, payload)
	case "webhook":
		webhookURL := strings.TrimSpace(target)
		if webhookURL == "" {
			webhookURL = r.cfg.Alert.WebhookURL
		}
		return r.sendChannelWebhookAlert("webhook", webhookURL, payload)
	default:
		return fmt.Errorf("unsupported alert test channel: %s", channel)
	}
}

func (r Runner) selectAddresses(job model.JobInfo, addresses []string) []string {
	return r.selectAddressResult(job, addresses).addresses
}

func (r Runner) selectAddressResult(job model.JobInfo, addresses []string) routeSelection {
	if len(addresses) == 0 {
		return routeSelection{message: "调度失败：执行器地址为空"}
	}
	strategy := strings.ToUpper(strings.TrimSpace(job.ExecutorRouteStrategy))
	switch strategy {
	case "SHARDING_BROADCAST":
		return routeSelection{addresses: addresses}
	case "LAST":
		return routeSelection{addresses: []string{addresses[len(addresses)-1]}}
	case "RANDOM":
		return routeSelection{addresses: []string{addresses[routeRandomInt(len(addresses))]}}
	case "CONSISTENT_HASH":
		return routeSelection{addresses: []string{consistentHashAddress(job.ID, addresses)}}
	case "ROUND":
		return routeSelection{addresses: []string{addresses[roundIndex(job.ID, len(addresses))]}}
	case "LEAST_FREQUENTLY_USED":
		return routeSelection{addresses: []string{lfuAddress(job.ID, addresses)}}
	case "LEAST_RECENTLY_USED":
		return routeSelection{addresses: []string{lruAddress(job.ID, addresses)}}
	case "FAILOVER":
		return r.firstResponsiveAddress(addresses, "心跳检测", func(client executorclient.ExecutorClient) (*protocol.ReturnT, error) {
			ret, err := client.Beat()
			return ret, err
		})
	case "BUSYOVER":
		return r.firstResponsiveAddress(addresses, "空闲检测", func(client executorclient.ExecutorClient) (*protocol.ReturnT, error) {
			ret, err := client.IdleBeat(protocol.IdleBeatParam{JobID: job.ID, LogID: 0})
			return ret, err
		})
	default:
		return routeSelection{addresses: []string{addresses[0]}}
	}
}

func shardingParamFor(job model.JobInfo, index int, total int) string {
	if strings.ToUpper(strings.TrimSpace(job.ExecutorRouteStrategy)) != "SHARDING_BROADCAST" {
		return ""
	}
	if total <= 0 {
		total = 1
	}
	if index < 0 {
		index = 0
	}
	return fmt.Sprintf("%d/%d", index, total)
}

func parseShardingParam(value string) (int, int) {
	parts := strings.Split(strings.TrimSpace(value), "/")
	if len(parts) != 2 {
		return 0, 0
	}
	index, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || index < 0 {
		return 0, 0
	}
	total, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil || total <= 0 {
		return 0, 0
	}
	return index, total
}

func (r Runner) firstResponsiveAddress(addresses []string, title string, probe func(executorclient.ExecutorClient) (*protocol.ReturnT, error)) routeSelection {
	var diagnostics []string
	for _, address := range addresses {
		client := executorclient.ExecutorClient{
			BaseURL: address,
			Token:   r.cfg.Executor.Token,
			Client:  &http.Client{Timeout: r.cfg.Executor.RunRequestTimeout()},
		}
		ret, err := probe(client)
		code := protocol.ReturnFailCode
		msg := ""
		if err != nil {
			msg = err.Error()
		} else if ret != nil {
			code = ret.Code
			msg = ret.Msg
		}
		diagnostics = append(diagnostics, fmt.Sprintf("%s：<br>address：%s<br>code：%d<br>msg：%s", title, address, code, msg))
		if err == nil && ret != nil && ret.Code == protocol.ReturnSuccessCode {
			return routeSelection{addresses: []string{address}, message: strings.Join(diagnostics, "<br><br>")}
		}
	}
	return routeSelection{message: strings.Join(diagnostics, "<br><br>")}
}

type consistentHashNode struct {
	hash    uint32
	address string
}

func routeRandomInt(limit int) int {
	if limit <= 0 {
		return 0
	}
	routeRandMu.Lock()
	defer routeRandMu.Unlock()
	return routeRand.Intn(limit)
}

func consistentHashAddress(jobID int64, addresses []string) string {
	if len(addresses) == 0 {
		return ""
	}
	if len(addresses) == 1 {
		return addresses[0]
	}
	ring := make(map[uint32]string, len(addresses)*consistentHashVirtualNodeNum)
	for _, address := range addresses {
		for i := 0; i < consistentHashVirtualNodeNum; i++ {
			addressHash := hashOnRing(fmt.Sprintf("SHARD-%s-NODE-%d", address, i))
			ring[addressHash] = address
		}
	}
	nodes := make([]consistentHashNode, 0, len(ring))
	for hash, address := range ring {
		nodes = append(nodes, consistentHashNode{hash: hash, address: address})
	}
	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].hash < nodes[j].hash
	})
	jobHash := hashOnRing(strconv.FormatInt(jobID, 10))
	index := sort.Search(len(nodes), func(i int) bool {
		return nodes[i].hash >= jobHash
	})
	if index == len(nodes) {
		index = 0
	}
	return nodes[index].address
}

func hashOnRing(key string) uint32 {
	digest := md5.Sum([]byte(key))
	return uint32(digest[3])<<24 |
		uint32(digest[2])<<16 |
		uint32(digest[1])<<8 |
		uint32(digest[0])
}

func roundIndex(jobID int64, total int) int {
	if total <= 1 {
		return 0
	}
	now := time.Now()
	roundRouteState.Lock()
	defer roundRouteState.Unlock()
	if now.After(roundRouteState.validUntil) {
		roundRouteState.counts = map[int64]int{}
		roundRouteState.validUntil = now.Add(routeStateTTL)
	}
	count, ok := roundRouteState.counts[jobID]
	if !ok || count > 1000000 {
		count = routeRandomInt(100)
	} else {
		count++
	}
	roundRouteState.counts[jobID] = count
	return count % total
}

func lfuAddress(jobID int64, addresses []string) string {
	if len(addresses) == 0 {
		return ""
	}
	if len(addresses) == 1 {
		return addresses[0]
	}
	now := time.Now()
	lfuRouteState.Lock()
	defer lfuRouteState.Unlock()
	if now.After(lfuRouteState.validUntil) {
		lfuRouteState.items = map[int64]map[string]int{}
		lfuRouteState.validUntil = now.Add(routeStateTTL)
	}
	item := lfuRouteState.items[jobID]
	if item == nil {
		item = map[string]int{}
		lfuRouteState.items[jobID] = item
	}
	currentAddresses := make(map[string]struct{}, len(addresses))
	for _, address := range addresses {
		currentAddresses[address] = struct{}{}
		if count, ok := item[address]; !ok || count > 1000000 {
			item[address] = routeRandomInt(len(addresses))
		}
	}
	for address := range item {
		if _, ok := currentAddresses[address]; !ok {
			delete(item, address)
		}
	}
	selectedAddress := ""
	selectedCount := 0
	for _, address := range addresses {
		count, ok := item[address]
		if !ok {
			continue
		}
		if selectedAddress == "" || count < selectedCount {
			selectedAddress = address
			selectedCount = count
		}
	}
	if selectedAddress == "" {
		return addresses[0]
	}
	item[selectedAddress] = selectedCount + 1
	return selectedAddress
}

func lruAddress(jobID int64, addresses []string) string {
	if len(addresses) == 0 {
		return ""
	}
	if len(addresses) == 1 {
		return addresses[0]
	}
	now := time.Now()
	lruRouteState.Lock()
	defer lruRouteState.Unlock()
	if now.After(lruRouteState.validUntil) {
		lruRouteState.items = map[int64][]string{}
		lruRouteState.validUntil = now.Add(routeStateTTL)
	}
	order := lruRouteState.items[jobID]
	currentAddresses := make(map[string]struct{}, len(addresses))
	for _, address := range addresses {
		currentAddresses[address] = struct{}{}
	}
	present := make(map[string]struct{}, len(addresses))
	filtered := make([]string, 0, len(addresses))
	for _, address := range order {
		if _, ok := currentAddresses[address]; !ok {
			continue
		}
		if _, ok := present[address]; ok {
			continue
		}
		filtered = append(filtered, address)
		present[address] = struct{}{}
	}
	for _, address := range addresses {
		if _, ok := present[address]; ok {
			continue
		}
		filtered = append(filtered, address)
		present[address] = struct{}{}
	}
	if len(filtered) == 0 {
		return addresses[0]
	}
	selectedAddress := filtered[0]
	filtered = append(filtered[1:], selectedAddress)
	lruRouteState.items[jobID] = filtered
	return selectedAddress
}

func (r Runner) runExecutor(job *model.JobInfo, logRow *model.JobLog, broadcastIndex int, broadcastTotal int) (string, int, string) {
	if broadcastTotal < 1 {
		broadcastTotal = 1
	}
	glue, err := r.repo.CurrentGlue(*job)
	if err != nil {
		return "failed", 500, fmt.Sprintf("读取 GLUE 源码失败: %s", err.Error())
	}
	param := protocol.TriggerParam{
		JobID:                 job.ID,
		ExecutorHandler:       job.ExecutorHandler,
		ExecutorParams:        job.ExecutorParam,
		ExecutorBlockStrategy: job.ExecutorBlockStrategy,
		ExecutorTimeout:       job.ExecutorTimeout,
		LogID:                 logRow.ID,
		LogDateTime:           triggerLogDateTime(logRow),
		GlueType:              job.GlueType,
		BroadcastIndex:        broadcastIndex,
		BroadcastTotal:        broadcastTotal,
	}
	if glue != nil {
		param.GlueType = glue.GlueType
		param.GlueSource = glue.GlueSource
		param.GlueUpdatetime = glue.UpdateTime.UnixMilli()
	}
	ret, err := r.executorClient(job, logRow).Run(param)
	if err != nil {
		return "failed", protocol.ReturnFailCode, err.Error()
	}
	msg := ret.Msg
	if msg == "" {
		msg = "success"
	}
	if ret.Code == protocol.ReturnSuccessCode {
		return "triggered", ret.Code, msg
	}
	return "failed", ret.Code, msg
}

func triggerLogDateTime(logRow *model.JobLog) int64 {
	if logRow != nil && logRow.TriggerTime != nil {
		return logRow.TriggerTime.UnixMilli()
	}
	return time.Now().UnixMilli()
}

func (r Runner) executorClient(job *model.JobInfo, logRow *model.JobLog) executorclient.ExecutorClient {
	timeout := r.cfg.Executor.RunRequestTimeout()
	if job.ExecutorTimeout > 0 {
		jobTimeout := time.Duration(job.ExecutorTimeout) * time.Second
		if jobTimeout > timeout {
			timeout = jobTimeout + 2*time.Second
		}
	}
	return executorclient.ExecutorClient{
		BaseURL: logRow.ExecutorAddress,
		Token:   r.cfg.Executor.Token,
		Client:  &http.Client{Timeout: timeout},
	}
}

func ParseChildJobIDs(value string) []int64 {
	return parseChildJobIDs(value)
}

func parseChildJobIDs(value string) []int64 {
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	ids := make([]int64, 0, len(parts))
	seen := map[int64]bool{}
	for _, part := range parts {
		id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil || id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

func normalizeAddressList(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	addresses := make([]string, 0, len(parts))
	for _, part := range parts {
		address := strings.TrimSpace(part)
		if address == "" {
			continue
		}
		addresses = append(addresses, address)
	}
	return addresses
}

func splitAlarmEmails(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	emails := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, part := range parts {
		email := strings.TrimSpace(part)
		if email == "" || seen[email] {
			continue
		}
		seen[email] = true
		emails = append(emails, email)
	}
	return emails
}
