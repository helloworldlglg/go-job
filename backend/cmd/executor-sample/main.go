package main

import (
	"log/slog"
	"os"

	"github.com/qingfang/go-job/backend/internal/executor"
)

func main() {
	srv := executor.NewSampleServer(executor.SampleConfig{
		Addr:    env("GO_JOB_EXECUTOR_ADDR", ":9999"),
		AppName: env("GO_JOB_EXECUTOR_APP_NAME", "go-job-executor-sample"),
		Token:   env("GO_JOB_EXECUTOR_TOKEN", "default_token"),
	})
	slog.Info("启动示例执行器", "addr", srv.Addr())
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
