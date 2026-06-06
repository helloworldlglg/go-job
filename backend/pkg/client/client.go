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

func (c ExecutorClient) post(path string, body interface{}) (*protocol.ReturnT, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequest(http.MethodPost, c.BaseURL+path, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("XXL-JOB-ACCESS-TOKEN", c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var ret protocol.ReturnT
	return &ret, json.NewDecoder(resp.Body).Decode(&ret)
}
