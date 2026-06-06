package executor

import "github.com/gofiber/fiber/v2"

type SampleConfig struct {
	Addr    string
	AppName string
	Token   string
}

type SampleServer struct {
	cfg SampleConfig
	app *fiber.App
}

func NewSampleServer(cfg SampleConfig) *SampleServer {
	app := fiber.New(fiber.Config{AppName: "go-job-executor-sample"})
	s := &SampleServer{cfg: cfg, app: app}
	app.Post("/beat", s.auth, func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"code": 200, "msg": "success"})
	})
	app.Post("/idleBeat", s.auth, func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"code": 200, "msg": "success"})
	})
	app.Post("/run", s.auth, func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"code": 200, "msg": "sample handler executed"})
	})
	app.Post("/kill", s.auth, func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"code": 200, "msg": "success"})
	})
	app.Post("/log", s.auth, func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"code": 200, "content": "sample log", "fromLineNum": 1, "toLineNum": 1})
	})
	return s
}

func (s *SampleServer) Addr() string {
	return s.cfg.Addr
}

func (s *SampleServer) Listen() error {
	return s.app.Listen(s.cfg.Addr)
}

func (s *SampleServer) auth(c *fiber.Ctx) error {
	if s.cfg.Token != "" && c.Get("XXL-JOB-ACCESS-TOKEN") != s.cfg.Token {
		return c.Status(401).JSON(fiber.Map{"code": 401, "msg": "执行器鉴权失败"})
	}
	return c.Next()
}
