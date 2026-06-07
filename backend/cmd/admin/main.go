package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/qingfang/go-job/backend/internal/admin"
	"github.com/qingfang/go-job/backend/internal/config"
)

func main() {
	cfg := config.Load()
	app, err := admin.NewApp(cfg, slog.New(slog.NewTextHandler(os.Stdout, nil)))
	if err != nil {
		slog.Error("启动失败", "err", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		if err := app.Shutdown(); err != nil {
			slog.Error("优雅停机失败", "err", err)
		}
	}()
	if err := app.Listen(cfg.HTTP.Addr); err != nil {
		slog.Error("监听失败", "err", err)
		os.Exit(1)
	}
}
