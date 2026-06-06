package main

import (
	"log/slog"
	"os"

	"github.com/qingfang/go-job/backend/internal/config"
	"github.com/qingfang/go-job/backend/internal/db"
)

func main() {
	cfg := config.Load()
	database, err := db.Connect(cfg.Database)
	if err != nil {
		slog.Error("数据库连接失败", "err", err)
		os.Exit(1)
	}
	defer database.Close()

	direction := "up"
	if len(os.Args) > 1 {
		direction = os.Args[1]
	}
	if err := db.RunMigrations(database, "migrations", direction); err != nil {
		slog.Error("迁移失败", "direction", direction, "err", err)
		os.Exit(1)
	}
}
