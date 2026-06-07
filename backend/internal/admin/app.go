package admin

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/gofiber/fiber/v2"

	"github.com/qingfang/go-job/backend/internal/config"
	"github.com/qingfang/go-job/backend/internal/db"
	"github.com/qingfang/go-job/backend/internal/router"
	"github.com/qingfang/go-job/backend/internal/scheduler"
	"github.com/qingfang/go-job/backend/internal/service"
)

func NewApp(cfg config.Config, logger *slog.Logger) (*fiber.App, error) {
	database, err := db.Connect(cfg.Database)
	if err != nil {
		return nil, err
	}
	if err := db.RunMigrations(database, migrationsDir(), "up"); err != nil {
		return nil, err
	}
	repo := service.NewRepository(database)
	repo.SetRegistryTTL(cfg.Executor.RegistryTTL())
	if err := repo.SeedAdmin(cfg.Admin.Username, cfg.Admin.Password); err != nil {
		return nil, err
	}
	app := fiber.New(fiber.Config{AppName: "go-job-admin"})
	app.Use(func(c *fiber.Ctx) error {
		logger.Debug("request", "method", c.Method(), "path", c.Path())
		return c.Next()
	})
	router.New(app, cfg, repo)
	if cfg.Scheduler.Enabled {
		s := scheduler.New(cfg, repo, logger)
		s.StartWithContext(context.Background())
		app.Hooks().OnShutdown(func() error {
			s.Stop()
			return nil
		})
	}
	return app, nil
}

func migrationsDir() string {
	candidates := []string{
		"migrations",
		filepath.Join("..", "..", "migrations"),
		filepath.Join("..", "..", "..", "migrations"),
	}
	for _, candidate := range candidates {
		if stat, err := os.Stat(candidate); err == nil && stat.IsDir() {
			return candidate
		}
	}
	return "migrations"
}
