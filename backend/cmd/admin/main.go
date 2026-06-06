package main

import (
	"log/slog"
	"os"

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
	if err := app.Listen(cfg.HTTP.Addr); err != nil {
		slog.Error("监听失败", "err", err)
		os.Exit(1)
	}
}
