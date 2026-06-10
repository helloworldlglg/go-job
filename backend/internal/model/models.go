package model

import "time"

type User struct {
	ID         int64     `db:"id" json:"id"`
	Username   string    `db:"username" json:"username"`
	Password   string    `db:"password" json:"-"`
	Token      string    `db:"token" json:"-"`
	Role       int       `db:"role" json:"role"`
	Permission string    `db:"permission" json:"permission"`
	CreatedAt  time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt  time.Time `db:"updated_at" json:"updatedAt"`
}

type JobGroup struct {
	ID           int64     `db:"id" json:"id"`
	AppName      string    `db:"app_name" json:"appName"`
	Title        string    `db:"title" json:"title"`
	AddressType  int       `db:"address_type" json:"addressType"`
	AddressList  string    `db:"address_list" json:"addressList"`
	RegistryList string    `db:"registry_list" json:"registryList"`
	CreatedAt    time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt    time.Time `db:"updated_at" json:"updatedAt"`
}

type JobInfo struct {
	ID                     int64      `db:"id" json:"id"`
	JobGroup               int64      `db:"job_group" json:"jobGroup"`
	JobDesc                string     `db:"job_desc" json:"jobDesc"`
	Author                 string     `db:"author" json:"author"`
	AlarmEmail             string     `db:"alarm_email" json:"alarmEmail"`
	ScheduleType           string     `db:"schedule_type" json:"scheduleType"`
	ScheduleConf           string     `db:"schedule_conf" json:"scheduleConf"`
	MisfireStrategy        string     `db:"misfire_strategy" json:"misfireStrategy"`
	ExecutorRouteStrategy  string     `db:"executor_route_strategy" json:"executorRouteStrategy"`
	ExecutorHandler        string     `db:"executor_handler" json:"executorHandler"`
	ExecutorParam          string     `db:"executor_param" json:"executorParam"`
	ExecutorBlockStrategy  string     `db:"executor_block_strategy" json:"executorBlockStrategy"`
	ExecutorTimeout        int        `db:"executor_timeout" json:"executorTimeout"`
	ExecutorFailRetryCount int        `db:"executor_fail_retry_count" json:"executorFailRetryCount"`
	GlueType               string     `db:"glue_type" json:"glueType"`
	GlueSource             string     `db:"glue_source" json:"glueSource,omitempty"`
	GlueRemark             string     `db:"glue_remark" json:"glueRemark,omitempty"`
	GlueUpdatetime         *time.Time `db:"glue_updatetime" json:"glueUpdatetime,omitempty"`
	ChildJobID             string     `db:"child_jobid" json:"childJobId"`
	TriggerStatus          int        `db:"trigger_status" json:"triggerStatus"`
	TriggerLastTime        int64      `db:"trigger_last_time" json:"triggerLastTime"`
	TriggerNextTime        int64      `db:"trigger_next_time" json:"triggerNextTime"`
	CreatedAt              time.Time  `db:"created_at" json:"createdAt"`
	UpdatedAt              time.Time  `db:"updated_at" json:"updatedAt"`
}

type RegistryEntry struct {
	ID            int64     `db:"id" json:"id"`
	RegistryGroup string    `db:"registry_group" json:"registryGroup"`
	RegistryKey   string    `db:"registry_key" json:"registryKey"`
	RegistryValue string    `db:"registry_value" json:"registryValue"`
	UpdateTime    time.Time `db:"update_time" json:"updateTime"`
}

type JobLog struct {
	ID                     int64      `db:"id" json:"id"`
	JobGroup               int64      `db:"job_group" json:"jobGroup"`
	JobID                  int64      `db:"job_id" json:"jobId"`
	ExecutorAddress        string     `db:"executor_address" json:"executorAddress"`
	ExecutorHandler        string     `db:"executor_handler" json:"executorHandler"`
	ExecutorParam          string     `db:"executor_param" json:"executorParam"`
	ExecutorShardingParam  string     `db:"executor_sharding_param" json:"executorShardingParam"`
	ExecutorFailRetryCount int        `db:"executor_fail_retry_count" json:"executorFailRetryCount"`
	TriggerTime            *time.Time `db:"trigger_time" json:"triggerTime"`
	TriggerCode            int        `db:"trigger_code" json:"triggerCode"`
	TriggerMsg             string     `db:"trigger_msg" json:"triggerMsg"`
	HandleTime             *time.Time `db:"handle_time" json:"handleTime"`
	HandleCode             int        `db:"handle_code" json:"handleCode"`
	HandleMsg              string     `db:"handle_msg" json:"handleMsg"`
	AlarmStatus            int        `db:"alarm_status" json:"alarmStatus"`
}

type LogReport struct {
	ID           int64     `db:"id" json:"id"`
	TriggerDay   time.Time `db:"trigger_day" json:"triggerDay"`
	RunningCount int       `db:"running_count" json:"runningCount"`
	SucCount     int       `db:"suc_count" json:"sucCount"`
	FailCount    int       `db:"fail_count" json:"failCount"`
	UpdateTime   time.Time `db:"update_time" json:"updateTime"`
}

type LogReportSummary struct {
	RunningCount   int `json:"runningCount"`
	SucCount       int `json:"sucCount"`
	FailCount      int `json:"failCount"`
	TotalCount     int `json:"totalCount"`
	ReportDayCount int `json:"reportDayCount"`
}

type LogReportRange struct {
	LatestTriggerDay   *time.Time `json:"latestTriggerDay"`
	EarliestTriggerDay *time.Time `json:"earliestTriggerDay"`
}

type LogReportOverview struct {
	Summary LogReportSummary `json:"summary"`
	Range   LogReportRange   `json:"range"`
	Latest  *LogReport       `json:"latest"`
	Items   []LogReport      `json:"items"`
}

type JobGlue struct {
	ID         int64     `db:"id" json:"id"`
	JobID      int64     `db:"job_id" json:"jobId"`
	GlueType   string    `db:"glue_type" json:"glueType"`
	GlueSource string    `db:"glue_source" json:"glueSource"`
	GlueRemark string    `db:"glue_remark" json:"glueRemark"`
	AddTime    time.Time `db:"add_time" json:"addTime"`
	UpdateTime time.Time `db:"update_time" json:"updateTime"`
}

type SystemConfig struct {
	Key       string    `db:"config_key" json:"key"`
	Value     string    `db:"config_value" json:"value"`
	CreatedAt time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}

type AlertHistory struct {
	ID              int64     `db:"id" json:"id"`
	Channel         string    `db:"channel" json:"channel"`
	Target          string    `db:"target" json:"target"`
	JobID           int64     `db:"job_id" json:"jobId"`
	JobDesc         string    `db:"job_desc" json:"jobDesc"`
	LogID           int64     `db:"log_id" json:"logId"`
	ExecutorAddress string    `db:"executor_address" json:"executorAddress"`
	HandleCode      int       `db:"handle_code" json:"handleCode"`
	HandleMsg       string    `db:"handle_msg" json:"handleMsg"`
	Status          string    `db:"status" json:"status"`
	ResponseBody    string    `db:"response_body" json:"responseBody"`
	CreatedAt       time.Time `db:"created_at" json:"createdAt"`
}
