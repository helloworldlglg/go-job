package client

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/qingfang/go-job/backend/pkg/protocol"
)

type ExecutorClient struct {
	BaseURL string
	Token   string
	Client  *http.Client
}

func (c ExecutorClient) Run(param protocol.TriggerParam) (*protocol.ReturnT, error) {
	return c.post("/run", param)
}

func (c ExecutorClient) Beat() (*protocol.ReturnT, error) {
	return c.post("/beat", map[string]string{})
}

func (c ExecutorClient) Registry(param protocol.RegistryParam) (*protocol.ReturnT, error) {
	return c.post("/api/executor/registry", param)
}

func (c ExecutorClient) Callback(params []protocol.HandleCallbackParam) (*protocol.ReturnT, error) {
	return c.post("/api/executor/callback", params)
}

func (c ExecutorClient) IdleBeat(param protocol.IdleBeatParam) (*protocol.ReturnT, error) {
	return c.post("/idleBeat", param)
}

func (c ExecutorClient) Kill(param protocol.KillParam) (*protocol.ReturnT, error) {
	return c.post("/kill", param)
}

func (c ExecutorClient) Log(param protocol.LogParam) (*protocol.LogResult, error) {
	var ret protocol.LogResult
	if err := c.postInto("/log", param, &ret); err != nil {
		return nil, err
	}
	return &ret, nil
}

func (c ExecutorClient) post(path string, body interface{}) (*protocol.ReturnT, error) {
	var ret protocol.ReturnT
	if err := c.postInto(path, body, &ret); err != nil {
		return nil, err
	}
	return &ret, nil
}

func (c ExecutorClient) postInto(path string, body interface{}, target interface{}) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequest(http.MethodPost, c.BaseURL+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("XXL-JOB-ACCESS-TOKEN", c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(target)
}
