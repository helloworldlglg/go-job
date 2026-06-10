package protocol

import "encoding/json"

const (
	ExecutorAccessTokenHeader    = "XXL-JOB-ACCESS-TOKEN"
	ExecutorAccessTokenAltHeader = "X-Executor-Token"
	ReturnSuccessCode            = 200
	ReturnFailCode               = 500
	ReturnTimeoutCode            = 502
)

type ReturnT struct {
	Code    int         `json:"code"`
	Msg     string      `json:"msg,omitempty"`
	Data    interface{} `json:"data,omitempty"`
	Content interface{} `json:"content,omitempty"`
}

func (r *ReturnT) UnmarshalJSON(data []byte) error {
	var value struct {
		Code    int             `json:"code"`
		Msg     string          `json:"msg"`
		Data    json.RawMessage `json:"data"`
		Content json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*r = ReturnT{
		Code: value.Code,
		Msg:  value.Msg,
	}
	if decoded, ok, err := decodeReturnPayload(value.Data); err != nil {
		return err
	} else if ok {
		r.Data = decoded
	}
	if decoded, ok, err := decodeReturnPayload(value.Content); err != nil {
		return err
	} else if ok {
		r.Content = decoded
	}
	if r.Content == nil {
		r.Content = r.Data
	}
	if r.Data == nil {
		r.Data = r.Content
	}
	return nil
}

func (r ReturnT) IsSuccess() bool {
	return r.Code == ReturnSuccessCode
}

func SuccessReturnT(content ...interface{}) *ReturnT {
	ret := &ReturnT{Code: ReturnSuccessCode, Msg: "Success"}
	if len(content) > 0 {
		ret.Data = content[0]
		ret.Content = content[0]
	}
	return ret
}

func FailReturnT(msg string) *ReturnT {
	if msg == "" {
		msg = "Fail"
	}
	return &ReturnT{Code: ReturnFailCode, Msg: msg}
}

func decodeReturnPayload(raw json.RawMessage) (interface{}, bool, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, false, nil
	}
	var value interface{}
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, false, err
	}
	return value, true, nil
}

type RegistryParam struct {
	RegistryGroup string `json:"registryGroup"`
	RegistryKey   string `json:"registryKey"`
	RegistryValue string `json:"registryValue"`
}

type TriggerParam struct {
	JobID                 int64  `json:"jobId"`
	ExecutorHandler       string `json:"executorHandler"`
	ExecutorParams        string `json:"executorParams"`
	ExecutorBlockStrategy string `json:"executorBlockStrategy"`
	ExecutorTimeout       int    `json:"executorTimeout"`
	LogID                 int64  `json:"logId"`
	LogDateTime           int64  `json:"logDateTime"`
	GlueType              string `json:"glueType"`
	GlueSource            string `json:"glueSource"`
	GlueUpdatetime        int64  `json:"glueUpdatetime"`
	BroadcastIndex        int    `json:"broadcastIndex"`
	BroadcastTotal        int    `json:"broadcastTotal"`
}

type LogParam struct {
	LogDateTim  int64 `json:"logDateTim,omitempty"`
	LogDateTime int64 `json:"logDateTime,omitempty"`
	LogID       int64 `json:"logId"`
	FromLineNum int   `json:"fromLineNum"`
}

type HandleCallbackParam struct {
	LogID       int64  `json:"logId"`
	LogDateTim  int64  `json:"logDateTim,omitempty"`
	LogDateTime int64  `json:"logDateTime,omitempty"`
	HandleCode  int    `json:"handleCode"`
	HandleMsg   string `json:"handleMsg"`
}

type IdleBeatParam struct {
	JobID int64 `json:"jobId"`
	LogID int64 `json:"logId,omitempty"`
}

type KillParam struct {
	JobID int64 `json:"jobId"`
	LogID int64 `json:"logId,omitempty"`
}

type LogResult struct {
	Code        int    `json:"code"`
	Msg         string `json:"msg,omitempty"`
	Content     string `json:"content,omitempty"`
	LogContent  string `json:"logContent,omitempty"`
	FromLineNum int    `json:"fromLineNum"`
	ToLineNum   int    `json:"toLineNum"`
	End         bool   `json:"end,omitempty"`
	IsEnd       bool   `json:"isEnd,omitempty"`
}

type LogReturnT struct {
	Code    int       `json:"code"`
	Msg     string    `json:"msg,omitempty"`
	Content LogResult `json:"content"`
}

func (r *LogReturnT) UnmarshalJSON(data []byte) error {
	var value struct {
		Code        int             `json:"code"`
		Msg         string          `json:"msg"`
		Content     json.RawMessage `json:"content"`
		Data        json.RawMessage `json:"data"`
		LogContent  string          `json:"logContent"`
		FromLineNum int             `json:"fromLineNum"`
		ToLineNum   int             `json:"toLineNum"`
		End         bool            `json:"end"`
		IsEnd       bool            `json:"isEnd"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	result := LogResult{
		Code:        value.Code,
		Msg:         value.Msg,
		LogContent:  value.LogContent,
		FromLineNum: value.FromLineNum,
		ToLineNum:   value.ToLineNum,
		End:         value.End || value.IsEnd,
	}
	if nested, ok, err := decodeLogResultPayload(value.Content); err != nil {
		return err
	} else if ok {
		result = mergeLogResult(result, nested)
	}
	if result.Content == "" && result.LogContent == "" {
		if nested, ok, err := decodeLogResultPayload(value.Data); err != nil {
			return err
		} else if ok {
			result = mergeLogResult(result, nested)
		}
	}
	result.Code = value.Code
	result.Msg = value.Msg
	normalizeLogResultAliases(&result)
	*r = LogReturnT{
		Code:    result.Code,
		Msg:     result.Msg,
		Content: result,
	}
	return nil
}

func (r LogReturnT) Flatten() LogResult {
	result := r.Content
	result.Code = r.Code
	result.Msg = r.Msg
	normalizeLogResultAliases(&result)
	return result
}

func FailLogReturnT(msg string) *LogReturnT {
	if msg == "" {
		msg = "Fail"
	}
	return &LogReturnT{
		Code: ReturnFailCode,
		Msg:  msg,
		Content: LogResult{
			Code:  ReturnFailCode,
			Msg:   msg,
			End:   true,
			IsEnd: true,
		},
	}
}

func (r *LogResult) UnmarshalJSON(data []byte) error {
	var value struct {
		Code        int             `json:"code"`
		Msg         string          `json:"msg"`
		Content     json.RawMessage `json:"content"`
		LogContent  string          `json:"logContent"`
		FromLineNum int             `json:"fromLineNum"`
		ToLineNum   int             `json:"toLineNum"`
		End         bool            `json:"end"`
		IsEnd       bool            `json:"isEnd"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	result := LogResult{
		Code:        value.Code,
		Msg:         value.Msg,
		LogContent:  value.LogContent,
		FromLineNum: value.FromLineNum,
		ToLineNum:   value.ToLineNum,
		End:         value.End || value.IsEnd,
	}
	if len(value.Content) > 0 && string(value.Content) != "null" {
		var contentText string
		if err := json.Unmarshal(value.Content, &contentText); err == nil {
			result.Content = contentText
		} else {
			var nested struct {
				Content     string `json:"content"`
				LogContent  string `json:"logContent"`
				FromLineNum int    `json:"fromLineNum"`
				ToLineNum   int    `json:"toLineNum"`
				End         bool   `json:"end"`
				IsEnd       bool   `json:"isEnd"`
			}
			if err := json.Unmarshal(value.Content, &nested); err != nil {
				return err
			}
			result.Content = nested.Content
			result.LogContent = nested.LogContent
			result.FromLineNum = nested.FromLineNum
			result.ToLineNum = nested.ToLineNum
			result.End = nested.End || nested.IsEnd
		}
	}
	if result.Content == "" {
		result.Content = result.LogContent
	}
	if result.LogContent == "" {
		result.LogContent = result.Content
	}
	result.IsEnd = result.End
	*r = result
	return nil
}

func decodeLogResultPayload(raw json.RawMessage) (LogResult, bool, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return LogResult{}, false, nil
	}
	var contentText string
	if err := json.Unmarshal(raw, &contentText); err == nil {
		result := LogResult{Content: contentText, LogContent: contentText}
		return result, true, nil
	}
	var result LogResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return LogResult{}, false, err
	}
	normalizeLogResultAliases(&result)
	return result, true, nil
}

func normalizeLogResultAliases(result *LogResult) {
	if result.Content == "" {
		result.Content = result.LogContent
	}
	if result.LogContent == "" {
		result.LogContent = result.Content
	}
	result.IsEnd = result.End
}

func mergeLogResult(base LogResult, overlay LogResult) LogResult {
	if overlay.Code != 0 {
		base.Code = overlay.Code
	}
	if overlay.Msg != "" {
		base.Msg = overlay.Msg
	}
	if overlay.Content != "" {
		base.Content = overlay.Content
	}
	if overlay.LogContent != "" {
		base.LogContent = overlay.LogContent
	}
	if overlay.FromLineNum != 0 {
		base.FromLineNum = overlay.FromLineNum
	}
	if overlay.ToLineNum != 0 {
		base.ToLineNum = overlay.ToLineNum
	}
	if overlay.End || overlay.IsEnd {
		base.End = true
	}
	return base
}
