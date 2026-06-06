package config

import "os"

type Config struct {
	Env       string
	HTTP      HTTPConfig
	Database  DatabaseConfig
	Security  SecurityConfig
	Executor  ExecutorConfig
	Scheduler SchedulerConfig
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

type ExecutorConfig struct {
	Token string
}

type SchedulerConfig struct {
	Enabled bool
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
		Executor: ExecutorConfig{
			Token: env("GO_JOB_EXECUTOR_TOKEN", "default_token"),
		},
		Scheduler: SchedulerConfig{
			Enabled: env("GO_JOB_SCHEDULER_ENABLED", "true") != "false",
		},
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
