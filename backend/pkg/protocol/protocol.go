package protocol

type ReturnT struct {
	Code    int         `json:"code"`
	Msg     string      `json:"msg,omitempty"`
	Content interface{} `json:"content,omitempty"`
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
	Content     string `json:"content"`
	FromLineNum int    `json:"fromLineNum"`
	ToLineNum   int    `json:"toLineNum"`
	End         bool   `json:"end"`
}
