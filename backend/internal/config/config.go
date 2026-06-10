package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Env       string
	HTTP      HTTPConfig
	Database  DatabaseConfig
	Security  SecurityConfig
	Admin     AdminConfig
	Executor  ExecutorConfig
	Scheduler SchedulerConfig
	Alert     AlertConfig
}

type HTTPConfig struct {
	Addr string
}

type DatabaseConfig struct {
	Driver string
	DSN    string
}

type SecurityConfig struct {
	JWTSecret string
}

type AdminConfig struct {
	Username string
	Password string
}

type ExecutorConfig struct {
	Token                        string
	RegistryTTLSeconds           int
	RunRequestTimeoutSeconds     int
	ControlRequestTimeoutSeconds int
}

type SchedulerConfig struct {
	Enabled               bool
	MaxConcurrentTriggers int
	TriggerPoolFastMax    int
	TriggerPoolSlowMax    int
	LogRetentionDays      int
}

type AlertConfig struct {
	WebhookURL         string
	DingTalkWebhookURL string
	WeComWebhookURL    string
	SMTPHost           string
	SMTPPort           int
	SMTPUsername       string
	SMTPPassword       string
	SMTPFrom           string
	RetryCount         int
}

func Load() Config {
	return Config{
		Env: env("GO_JOB_ENV", "dev"),
		HTTP: HTTPConfig{
			Addr: env("GO_JOB_HTTP_ADDR", ":8080"),
		},
		Database: DatabaseConfig{
			Driver: env("GO_JOB_DATABASE_DRIVER", "sqlite3"),
			DSN:    env("GO_JOB_DATABASE_DSN", "file:go-job?mode=memory&cache=shared"),
		},
		Security: SecurityConfig{
			JWTSecret: env("GO_JOB_JWT_SECRET", "change-me"),
		},
		Admin: AdminConfig{
			Username: env("GO_JOB_ADMIN_USER", "admin"),
			Password: env("GO_JOB_ADMIN_PASSWORD", "admin123"),
		},
		Executor: ExecutorConfig{
			Token:                        env("GO_JOB_EXECUTOR_TOKEN", "default_token"),
			RegistryTTLSeconds:           envInt("GO_JOB_EXECUTOR_REGISTRY_TTL_SECONDS", 90),
			RunRequestTimeoutSeconds:     envInt("GO_JOB_EXECUTOR_RUN_REQUEST_TIMEOUT_SECONDS", 30),
			ControlRequestTimeoutSeconds: envInt("GO_JOB_EXECUTOR_CONTROL_REQUEST_TIMEOUT_SECONDS", 3),
		},
		Scheduler: SchedulerConfig{
			Enabled:               env("GO_JOB_SCHEDULER_ENABLED", "true") == "true",
			MaxConcurrentTriggers: envInt("GO_JOB_SCHEDULER_MAX_CONCURRENT_TRIGGERS", 200),
			TriggerPoolFastMax:    envInt("GO_JOB_SCHEDULER_TRIGGER_POOL_FAST_MAX", 200),
			TriggerPoolSlowMax:    envInt("GO_JOB_SCHEDULER_TRIGGER_POOL_SLOW_MAX", 100),
			LogRetentionDays:      envInt("GO_JOB_LOG_RETENTION_DAYS", 30),
		},
		Alert: AlertConfig{
			WebhookURL:         env("GO_JOB_ALERT_WEBHOOK_URL", ""),
			DingTalkWebhookURL: env("GO_JOB_ALERT_DINGTALK_WEBHOOK_URL", ""),
			WeComWebhookURL:    env("GO_JOB_ALERT_WECOM_WEBHOOK_URL", ""),
			SMTPHost:           env("GO_JOB_ALERT_SMTP_HOST", ""),
			SMTPPort:           envInt("GO_JOB_ALERT_SMTP_PORT", 25),
			SMTPUsername:       env("GO_JOB_ALERT_SMTP_USERNAME", ""),
			SMTPPassword:       env("GO_JOB_ALERT_SMTP_PASSWORD", ""),
			SMTPFrom:           env("GO_JOB_ALERT_SMTP_FROM", ""),
			RetryCount:         envInt("GO_JOB_ALERT_RETRY_COUNT", 0),
		},
	}
}

func (c ExecutorConfig) RegistryTTL() time.Duration {
	if c.RegistryTTLSeconds <= 0 {
		return 90 * time.Second
	}
	return time.Duration(c.RegistryTTLSeconds) * time.Second
}

func (c ExecutorConfig) RunRequestTimeout() time.Duration {
	if c.RunRequestTimeoutSeconds <= 0 {
		return 30 * time.Second
	}
	return time.Duration(c.RunRequestTimeoutSeconds) * time.Second
}

func (c ExecutorConfig) ControlRequestTimeout() time.Duration {
	if c.ControlRequestTimeoutSeconds <= 0 {
		return 3 * time.Second
	}
	return time.Duration(c.ControlRequestTimeoutSeconds) * time.Second
}

func (c SchedulerConfig) TriggerConcurrency() int {
	if c.MaxConcurrentTriggers <= 0 {
		return 200
	}
	return c.MaxConcurrentTriggers
}

func (c SchedulerConfig) FastTriggerConcurrency() int {
	if c.TriggerPoolFastMax > 0 {
		if c.TriggerPoolFastMax < 200 {
			return 200
		}
		return c.TriggerPoolFastMax
	}
	if c.TriggerConcurrency() < 200 {
		return 200
	}
	return c.TriggerConcurrency()
}

func (c SchedulerConfig) SlowTriggerConcurrency() int {
	if c.TriggerPoolSlowMax > 0 {
		if c.TriggerPoolSlowMax < 100 {
			return 100
		}
		return c.TriggerPoolSlowMax
	}
	fallback := c.TriggerConcurrency() / 2
	if fallback < 100 {
		return 100
	}
	return fallback
}

func (c SchedulerConfig) EffectiveLogRetentionDays() int {
	if c.LogRetentionDays < 3 {
		return -1
	}
	return c.LogRetentionDays
}

func (c AlertConfig) DeliveryAttempts() int {
	if c.RetryCount <= 0 {
		return 1
	}
	return 1 + c.RetryCount
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := env(key, "")
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
