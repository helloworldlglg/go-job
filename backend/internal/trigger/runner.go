package trigger

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"html"
	"math/rand"
	"net/http"
	"net/smtp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/qingfang/go-job/backend/internal/config"
	"github.com/qingfang/go-job/backend/internal/model"
	"github.com/qingfang/go-job/backend/internal/service"
	executorclient "github.com/qingfang/go-job/backend/pkg/client"
	"github.com/qingfang/go-job/backend/pkg/protocol"
)

const maxChildDepth = 4

type Runner struct {
	cfg  config.Config
	repo *service.Repository
}

type ManualTriggerOptions struct {
	ExecutorParam string
	AddressList   string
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

func (r Runner) Trigger(jobID int64) (Result, error) {
	return r.trigger(jobID, 0, ManualTriggerOptions{})
}

func (r Runner) TriggerWithOptions(jobID int64, options ManualTriggerOptions) (Result, error) {
	return r.trigger(jobID, 0, options)
}

func (r Runner) TriggerWithOptionsAsync(jobID int64, options ManualTriggerOptions) (Result, error) {
	job, err := r.repo.GetJob(jobID)
	if err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(options.ExecutorParam) != "" {
		job.ExecutorParam = strings.TrimSpace(options.ExecutorParam)
	}
	addresses, err := r.repo.ExecutorAddresses(job.JobGroup)
	if err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(options.AddressList) != "" {
		addresses = normalizeAddressList(options.AddressList)
	}
	selectedAddresses := r.selectAddresses(*job, addresses)
	if len(selectedAddresses) == 0 {
		logRow, err := r.repo.CreateTriggerLogWithAddress(*job, "", "触发已创建")
		if err != nil {
			return Result{}, err
		}
		result := Result{Status: "no_executor", LogID: logRow.ID, LogIDs: []int64{logRow.ID}, Summary: "未找到可用执行器地址"}
		if err := r.repo.UpdateLogHandle(logRow.ID, 500, "未找到可用执行器地址"); err != nil {
			return result, err
		}
		r.sendFailureAlert(*job, logRow, 500, "未找到可用执行器地址")
		return result, nil
	}

	result := Result{Status: "triggered"}
	pending := make([]pendingExecution, 0, len(selectedAddresses))
	for index, address := range selectedAddresses {
		triggerMsg := "触发已创建"
		if len(selectedAddresses) > 1 {
			triggerMsg = fmt.Sprintf("分片触发已创建 %d/%d", index+1, len(selectedAddresses))
		}
		logRow, err := r.repo.CreateTriggerLogWithAddress(*job, address, triggerMsg)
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
			broadcastTotal: len(selectedAddresses),
		})
	}
	go r.finishPendingExecutions(pending)
	return result, nil
}

func (r Runner) trigger(jobID int64, depth int, options ManualTriggerOptions) (Result, error) {
	job, err := r.repo.GetJob(jobID)
	if err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(options.ExecutorParam) != "" {
		job.ExecutorParam = strings.TrimSpace(options.ExecutorParam)
	}
	addresses, err := r.repo.ExecutorAddresses(job.JobGroup)
	if err != nil {
		return Result{}, err
	}
	if depth == 0 && strings.TrimSpace(options.AddressList) != "" {
		addresses = normalizeAddressList(options.AddressList)
	}
	selectedAddresses := r.selectAddresses(*job, addresses)
	if len(selectedAddresses) == 0 {
		logRow, err := r.repo.CreateTriggerLogWithAddress(*job, "", "触发已创建")
		if err != nil {
			return Result{}, err
		}
		result := Result{Status: "no_executor", LogID: logRow.ID, LogIDs: []int64{logRow.ID}, Summary: "未找到可用执行器地址"}
		if err := r.repo.UpdateLogHandle(logRow.ID, 500, "未找到可用执行器地址"); err != nil {
			return result, err
		}
		r.sendFailureAlert(*job, logRow, 500, "未找到可用执行器地址")
		return result, nil
	}

	result := Result{Status: "triggered"}
	allSucceeded := true
	messages := make([]string, 0, len(selectedAddresses))
	for index, address := range selectedAddresses {
		triggerMsg := "触发已创建"
		if len(selectedAddresses) > 1 {
			triggerMsg = fmt.Sprintf("分片触发已创建 %d/%d", index+1, len(selectedAddresses))
		}
		logRow, err := r.repo.CreateTriggerLogWithAddress(*job, address, triggerMsg)
		if err != nil {
			return result, err
		}
		if result.LogID == 0 {
			result.LogID = logRow.ID
		}
		result.LogIDs = append(result.LogIDs, logRow.ID)
		status, code, msg := r.runExecutor(job, logRow, index, len(selectedAddresses))
		if status != "handled" {
			allSucceeded = false
		}
		messages = append(messages, fmt.Sprintf("%s: %s", address, status))
		if err := r.repo.UpdateLogHandle(logRow.ID, code, msg); err != nil {
			return result, err
		}
		if code != 200 {
			r.sendFailureAlert(*job, logRow, code, msg)
		}
	}
	if !allSucceeded {
		result.Status = "failed"
		result.Summary = formatTriggerSummary(messages)
		return result, nil
	}
	result.Status = "handled"
	if len(messages) > 1 {
		broadcastSummary := formatBroadcastSummary(messages)
		result.Summary = broadcastSummary
		for _, logID := range result.LogIDs {
			logRow, err := r.repo.GetLog(logID)
			if err != nil {
				return result, err
			}
			handleMsg := strings.TrimSpace(logRow.HandleMsg)
			if handleMsg != "" {
				handleMsg += "\n\n"
			}
			handleMsg += broadcastSummary
			if err := r.repo.UpdateLogHandle(logID, logRow.HandleCode, handleMsg); err != nil {
				return result, err
			}
		}
	}
	if depth < maxChildDepth {
		childIDs := parseChildJobIDs(job.ChildJobID)
		for _, childID := range childIDs {
			childResult, err := r.trigger(childID, depth+1, ManualTriggerOptions{})
			if err != nil {
				return result, err
			}
			result.ChildLogIDs = append(result.ChildLogIDs, childResult.LogID)
		}
	}
	if depth == 0 && len(result.ChildLogIDs) > 0 {
		childSummary := formatChildTriggerSummary(parseChildJobIDs(job.ChildJobID), result.ChildLogIDs)
		if strings.TrimSpace(result.Summary) != "" {
			result.Summary += "\n\n" + childSummary
		} else {
			result.Summary = childSummary
		}
		for _, logID := range result.LogIDs {
			logRow, err := r.repo.GetLog(logID)
			if err != nil {
				return result, err
			}
			handleMsg := strings.TrimSpace(logRow.HandleMsg)
			if handleMsg != "" {
				handleMsg += "\n\n"
			}
			handleMsg += childSummary
			if err := r.repo.UpdateLogHandle(logID, logRow.HandleCode, handleMsg); err != nil {
				return result, err
			}
		}
	}
	if len(messages) > 1 {
		result.Status = "broadcast_handled"
	}
	return result, nil
}

func (r Runner) finishPendingExecutions(pending []pendingExecution) {
	if len(pending) == 0 {
		return
	}
	allSucceeded := true
	messages := make([]string, 0, len(pending))
	for _, item := range pending {
		status, code, msg := r.runExecutor(&item.job, item.logRow, item.broadcastIndex, item.broadcastTotal)
		if status != "handled" {
			allSucceeded = false
		}
		messages = append(messages, fmt.Sprintf("%s: %s", item.logRow.ExecutorAddress, status))
		if err := r.repo.UpdateLogHandle(item.logRow.ID, code, msg); err != nil {
			continue
		}
		if code != 200 {
			r.sendFailureAlert(item.job, item.logRow, code, msg)
		}
	}
	if len(pending) <= 1 || !allSucceeded {
		return
	}
	broadcastSummary := formatBroadcastSummary(messages)
	for _, item := range pending {
		logRow, err := r.repo.GetLog(item.logRow.ID)
		if err != nil {
			continue
		}
		handleMsg := strings.TrimSpace(logRow.HandleMsg)
		if handleMsg != "" {
			handleMsg += "\n\n"
		}
		handleMsg += broadcastSummary
		_ = r.repo.UpdateLogHandle(logRow.ID, logRow.HandleCode, handleMsg)
	}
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

func (r Runner) sendFailureAlert(job model.JobInfo, logRow *model.JobLog, code int, msg string) {
	recipients := splitAlarmEmails(job.AlarmEmail)
	if len(recipients) == 0 {
		return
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
	r.retryAlertDelivery(func() error {
		return r.sendWebhookAlert(payload)
	})
	r.retryAlertDelivery(func() error {
		return r.sendChannelWebhookAlert("dingtalk", r.cfg.Alert.DingTalkWebhookURL, payload)
	})
	r.retryAlertDelivery(func() error {
		return r.sendChannelWebhookAlert("wecom", r.cfg.Alert.WeComWebhookURL, payload)
	})
	r.retryAlertDelivery(func() error {
		return r.sendSMTPAlert(payload)
	})
}

func (r Runner) retryAlertDelivery(send func() error) {
	var err error
	for attempt := 0; attempt < r.cfg.Alert.DeliveryAttempts(); attempt++ {
		if err = send(); err == nil {
			return
		}
	}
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
	if len(addresses) == 0 {
		return nil
	}
	strategy := strings.ToUpper(strings.TrimSpace(job.ExecutorRouteStrategy))
	switch strategy {
	case "SHARDING_BROADCAST":
		return addresses
	case "LAST":
		return []string{addresses[len(addresses)-1]}
	case "RANDOM":
		return []string{addresses[rand.New(rand.NewSource(time.Now().UnixNano())).Intn(len(addresses))]}
	case "CONSISTENT_HASH":
		return []string{addresses[consistentIndex(job.ExecutorHandler, len(addresses))]}
	case "ROUND":
		return []string{addresses[roundIndex(job, len(addresses))]}
	case "LEAST_FREQUENTLY_USED":
		return r.selectLeastUsedAddress(job, addresses, false)
	case "LEAST_RECENTLY_USED":
		return r.selectLeastUsedAddress(job, addresses, true)
	case "FAILOVER":
		return r.firstResponsiveAddress(addresses, func(client executorclient.ExecutorClient) bool {
			ret, err := client.Beat()
			return err == nil && ret.Code == 200
		})
	case "BUSYOVER":
		return r.firstResponsiveAddress(addresses, func(client executorclient.ExecutorClient) bool {
			ret, err := client.IdleBeat(protocol.IdleBeatParam{JobID: job.ID, LogID: 0})
			return err == nil && ret.Code == 200
		})
	default:
		return []string{addresses[0]}
	}
}

func (r Runner) selectLeastUsedAddress(job model.JobInfo, addresses []string, preferOldest bool) []string {
	counts, lastUsed, err := r.repo.AddressUsageStats(job.JobGroup, job.ID, addresses)
	if err != nil {
		return []string{addresses[0]}
	}
	ordered := append([]string(nil), addresses...)
	sort.SliceStable(ordered, func(i, j int) bool {
		left := ordered[i]
		right := ordered[j]
		if counts[left] != counts[right] {
			return counts[left] < counts[right]
		}
		leftTime, leftOK := lastUsed[left]
		rightTime, rightOK := lastUsed[right]
		if leftOK != rightOK {
			return !leftOK
		}
		if leftOK && rightOK && !leftTime.Equal(rightTime) {
			if preferOldest {
				return leftTime.Before(rightTime)
			}
			return leftTime.After(rightTime)
		}
		return left < right
	})
	return []string{ordered[0]}
}

func (r Runner) firstResponsiveAddress(addresses []string, probe func(executorclient.ExecutorClient) bool) []string {
	for _, address := range addresses {
		client := executorclient.ExecutorClient{
			BaseURL: address,
			Token:   r.cfg.Executor.Token,
			Client:  &http.Client{Timeout: 2 * time.Second},
		}
		if probe(client) {
			return []string{address}
		}
	}
	return nil
}

func consistentIndex(key string, total int) int {
	if total <= 1 {
		return 0
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(key))
	return int(hash.Sum32() % uint32(total))
}

func roundIndex(job model.JobInfo, total int) int {
	if total <= 1 {
		return 0
	}
	base := job.TriggerLastTime
	if base == 0 {
		base = time.Now().UnixNano()
	}
	return int(base % int64(total))
}

func (r Runner) runExecutor(job *model.JobInfo, logRow *model.JobLog, broadcastIndex int, broadcastTotal int) (string, int, string) {
	attempts := 1 + job.ExecutorFailRetryCount
	if attempts < 1 {
		attempts = 1
	}
	if broadcastTotal < 1 {
		broadcastTotal = 1
	}
	messages := make([]string, 0, attempts)
	finalCode := 500
	glue, err := r.repo.LatestGlue(job.ID)
	if err != nil {
		return "failed", 500, fmt.Sprintf("读取 GLUE 源码失败: %s", err.Error())
	}
	for attempt := 1; attempt <= attempts; attempt++ {
		param := protocol.TriggerParam{
			JobID:                 job.ID,
			ExecutorHandler:       job.ExecutorHandler,
			ExecutorParams:        job.ExecutorParam,
			ExecutorBlockStrategy: job.ExecutorBlockStrategy,
			ExecutorTimeout:       job.ExecutorTimeout,
			LogID:                 logRow.ID,
			LogDateTime:           time.Now().UnixMilli(),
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
			finalCode = 500
			messages = append(messages, fmt.Sprintf("第%d次执行失败: %s", attempt, err.Error()))
			continue
		}
		finalCode = ret.Code
		msg := ret.Msg
		if msg == "" {
			msg = "success"
		}
		if ret.Code == 200 {
			messages = append(messages, fmt.Sprintf("第%d次执行成功: %s", attempt, msg))
			return "handled", ret.Code, strings.Join(messages, "\n")
		}
		messages = append(messages, fmt.Sprintf("第%d次执行失败: %s", attempt, msg))
	}
	return "failed", finalCode, strings.Join(messages, "\n")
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
	seen := map[string]bool{}
	for _, part := range parts {
		address := strings.TrimSpace(part)
		if address == "" || seen[address] {
			continue
		}
		seen[address] = true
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
