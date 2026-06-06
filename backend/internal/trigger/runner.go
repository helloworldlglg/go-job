package trigger

import (
	"fmt"
	"net/http"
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

type Result struct {
	Status      string
	LogID       int64
	ChildLogIDs []int64
}

func NewRunner(cfg config.Config, repo *service.Repository) Runner {
	return Runner{cfg: cfg, repo: repo}
}

func (r Runner) Trigger(jobID int64) (Result, error) {
	return r.trigger(jobID, 0)
}

func (r Runner) trigger(jobID int64, depth int) (Result, error) {
	job, logRow, err := r.repo.CreateTriggerLog(jobID)
	if err != nil {
		return Result{}, err
	}
	result := Result{Status: "triggered", LogID: logRow.ID}
	if logRow.ExecutorAddress == "" {
		result.Status = "no_executor"
		return result, r.repo.UpdateLogHandle(logRow.ID, 500, "未找到可用执行器地址")
	}
	status, code, msg := r.runExecutor(job, logRow)
	result.Status = status
	if err := r.repo.UpdateLogHandle(logRow.ID, code, msg); err != nil {
		return result, err
	}
	if code == 200 && depth < maxChildDepth {
		childIDs := parseChildJobIDs(job.ChildJobID)
		for _, childID := range childIDs {
			childResult, err := r.trigger(childID, depth+1)
			if err != nil {
				return result, err
			}
			result.ChildLogIDs = append(result.ChildLogIDs, childResult.LogID)
		}
	}
	return result, nil
}

func (r Runner) runExecutor(job *model.JobInfo, logRow *model.JobLog) (string, int, string) {
	attempts := 1 + job.ExecutorFailRetryCount
	if attempts < 1 {
		attempts = 1
	}
	messages := make([]string, 0, attempts)
	finalCode := 500
	for attempt := 1; attempt <= attempts; attempt++ {
		ret, err := r.executorClient(job, logRow).Run(protocol.TriggerParam{
			JobID:                 job.ID,
			ExecutorHandler:       job.ExecutorHandler,
			ExecutorParams:        job.ExecutorParam,
			ExecutorBlockStrategy: job.ExecutorBlockStrategy,
			ExecutorTimeout:       job.ExecutorTimeout,
			LogID:                 logRow.ID,
			LogDateTime:           time.Now().UnixMilli(),
			GlueType:              job.GlueType,
			BroadcastIndex:        0,
			BroadcastTotal:        1,
		})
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
	timeout := 5 * time.Second
	if job.ExecutorTimeout > 0 {
		timeout = time.Duration(job.ExecutorTimeout) * time.Second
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
