package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/qingfang/go-job/backend/internal/executor"
)

func main() {
	srv := executor.NewSampleServer(executor.SampleConfig{
		Addr:             env("GO_JOB_EXECUTOR_ADDR", ":9999"),
		RegistryAddress:  env("GO_JOB_EXECUTOR_REGISTRY_ADDRESS", ""),
		AppName:          env("GO_JOB_EXECUTOR_APP_NAME", "go-job-executor-sample"),
		Token:            env("GO_JOB_EXECUTOR_TOKEN", "default_token"),
		AdminURL:         env("GO_JOB_ADMIN_URL", ""),
		LogDir:           env("GO_JOB_EXECUTOR_LOG_DIR", ""),
		LogRetentionDays: envInt("GO_JOB_EXECUTOR_LOG_RETENTION_DAYS", 30),
		RegistryInterval: envDuration("GO_JOB_EXECUTOR_REGISTRY_INTERVAL", 30*time.Second),
		CallbackRetryInterval: envDuration(
			"GO_JOB_EXECUTOR_CALLBACK_RETRY_INTERVAL",
			30*time.Second,
		),
		RegistryHTTPClient: &http.Client{Timeout: 5 * time.Second},
		ShutdownGracePeriod: envDuration(
			"GO_JOB_EXECUTOR_SHUTDOWN_GRACE_PERIOD",
			5*time.Second,
		),
	})
	slog.Info("启动示例执行器", "addr", srv.Addr())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		if err := srv.Shutdown(); err != nil {
			slog.Error("示例执行器优雅停机失败", "err", err)
		}
	}()
	if err := srv.Listen(); err != nil {
		slog.Error("示例执行器停止", "err", err)
		os.Exit(1)
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return duration
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
