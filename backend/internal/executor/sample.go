package executor

import (
	"context"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	sdkexecutor "github.com/qingfang/go-job/backend/pkg/executor"
	"github.com/qingfang/go-job/backend/pkg/protocol"
)

type SampleConfig = sdkexecutor.ServerConfig

type SampleServer struct {
	app    *fiber.App
	server *sdkexecutor.Server
}

func NewSampleServer(cfg SampleConfig) *SampleServer {
	handlers := cfg.HandlerRegistry
	if handlers == nil {
		handlers = sdkexecutor.NewHandlerRegistry()
	}
	registerDefaultHandlers(handlers)
	cfg.HandlerRegistry = handlers
	if cfg.StartLogLine == "" {
		cfg.StartLogLine = "sample handler start"
	}
	cfg.EnableSleepMillisParam = true
	cfg.EnableFailOnceParam = true
	server := sdkexecutor.NewServer(cfg)
	return &SampleServer{
		app:    server.App(),
		server: server,
	}
}

func registerDefaultHandlers(handlers *sdkexecutor.HandlerRegistry) {
	defaultHandler := func(ctx context.Context, param protocol.TriggerParam, log sdkexecutor.LogFunc) (int, string) {
		log("sample handler executed")
		return 200, "sample handler executed"
	}
	for _, name := range []string{"demoJobHandler", "demoHandler", "sampleHandler"} {
		if _, ok := handlers.Load(name); ok {
			continue
		}
		if err := handlers.Register(name, defaultHandler); err != nil {
			slog.Default().Warn("示例执行器注册默认 handler 失败", "handler", name, "err", err)
		}
	}
}

func (s *SampleServer) Addr() string {
	return s.server.Addr()
}

func (s *SampleServer) Listen() error {
	return s.server.Listen()
}

func (s *SampleServer) Shutdown() error {
	return s.server.Shutdown()
}

func (s *SampleServer) StartRegistryLoop(ctx context.Context, logger *slog.Logger) {
	s.server.StartRegistryLoop(ctx, logger)
}
