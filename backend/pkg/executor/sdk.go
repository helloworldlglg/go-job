package executor

import (
	"net/http"
	"strings"
	"time"

	executorclient "github.com/qingfang/go-job/backend/pkg/client"
	"github.com/qingfang/go-job/backend/pkg/protocol"
)

// SDK exposes the admin/executor protocol as a reusable Go client surface.
type SDK struct {
	client executorclient.ExecutorClient
}

type Config struct {
	AdminURL    string
	ExecutorURL string
	Token       string
	HTTPClient  *http.Client
}

func New(config Config) SDK {
	baseURL := strings.TrimSpace(config.ExecutorURL)
	if baseURL == "" {
		baseURL = strings.TrimSpace(config.AdminURL)
	}
	client := config.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return SDK{
		client: executorclient.ExecutorClient{
			BaseURL: strings.TrimRight(baseURL, "/"),
			Token:   config.Token,
			Client:  client,
		},
	}
}

func (s SDK) Run(param protocol.TriggerParam) (*protocol.ReturnT, error) {
	return s.client.Run(param)
}

func (s SDK) Beat() (*protocol.ReturnT, error) {
	return s.client.Beat()
}

func (s SDK) IdleBeat(param protocol.IdleBeatParam) (*protocol.ReturnT, error) {
	return s.client.IdleBeat(param)
}

func (s SDK) Kill(param protocol.KillParam) (*protocol.ReturnT, error) {
	return s.client.Kill(param)
}

func (s SDK) Log(param protocol.LogParam) (*protocol.LogResult, error) {
	return s.client.Log(param)
}

func (s SDK) Registry(param protocol.RegistryParam) (*protocol.ReturnT, error) {
	return s.client.Registry(param)
}

func (s SDK) Callback(params []protocol.HandleCallbackParam) (*protocol.ReturnT, error) {
	return s.client.Callback(params)
}

