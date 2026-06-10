package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/qingfang/go-job/backend/pkg/protocol"
)

type ExecutorClient struct {
	BaseURL string
	Token   string
	Client  *http.Client
	Timeout time.Duration
}

type AdminClient struct {
	BaseURL string
	Token   string
	Client  *http.Client
	Timeout time.Duration
}

func (c ExecutorClient) Run(param protocol.TriggerParam) (*protocol.ReturnT, error) {
	return c.post("/run", param)
}

func (c ExecutorClient) Beat() (*protocol.ReturnT, error) {
	return c.post("/beat", "")
}

func (c ExecutorClient) Registry(param protocol.RegistryParam) (*protocol.ReturnT, error) {
	return c.adminClient().Registry(param)
}

func (c ExecutorClient) RegistryRemove(param protocol.RegistryParam) (*protocol.ReturnT, error) {
	return c.adminClient().RegistryRemove(param)
}

func (c ExecutorClient) Callback(params []protocol.HandleCallbackParam) (*protocol.ReturnT, error) {
	return c.adminClient().Callback(params)
}

func (c ExecutorClient) IdleBeat(param protocol.IdleBeatParam) (*protocol.ReturnT, error) {
	return c.post("/idleBeat", param)
}

func (c ExecutorClient) Kill(param protocol.KillParam) (*protocol.ReturnT, error) {
	return c.post("/kill", param)
}

func (c ExecutorClient) Log(param protocol.LogParam) (*protocol.LogResult, error) {
	ret, err := c.LogReturn(param)
	if err != nil {
		return nil, err
	}
	result := ret.Flatten()
	return &result, nil
}

func (c ExecutorClient) LogReturn(param protocol.LogParam) (*protocol.LogReturnT, error) {
	var ret protocol.LogReturnT
	if err := c.postInto("/log", param, &ret); err != nil {
		return protocol.FailLogReturnT(err.Error()), nil
	}
	return &ret, nil
}

func (c ExecutorClient) post(path string, body interface{}) (*protocol.ReturnT, error) {
	var ret protocol.ReturnT
	if err := c.postInto(path, body, &ret); err != nil {
		return protocol.FailReturnT(err.Error()), nil
	}
	return &ret, nil
}

func (c ExecutorClient) postInto(path string, body interface{}, target interface{}) error {
	return postInto(c.BaseURL, path, body, target, c.Token, c.Client, c.timeout())
}

func (c ExecutorClient) adminClient() AdminClient {
	return AdminClient{
		BaseURL: c.BaseURL,
		Token:   c.Token,
		Client:  c.Client,
		Timeout: c.Timeout,
	}
}

func (c ExecutorClient) timeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return 3 * time.Second
}

func (c AdminClient) Registry(param protocol.RegistryParam) (*protocol.ReturnT, error) {
	return c.post("/api/registry", param)
}

func (c AdminClient) RegistryRemove(param protocol.RegistryParam) (*protocol.ReturnT, error) {
	return c.post("/api/registryRemove", param)
}

func (c AdminClient) Callback(params []protocol.HandleCallbackParam) (*protocol.ReturnT, error) {
	return c.post("/api/callback", params)
}

func (c AdminClient) post(path string, body interface{}) (*protocol.ReturnT, error) {
	var ret protocol.ReturnT
	if err := c.postInto(path, body, &ret); err != nil {
		return protocol.FailReturnT(err.Error()), nil
	}
	return &ret, nil
}

func (c AdminClient) postInto(path string, body interface{}, target interface{}) error {
	return postInto(c.BaseURL, path, body, target, c.Token, c.Client, c.timeout())
}

func (c AdminClient) timeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return 3 * time.Second
}

func postInto(baseURL string, path string, body interface{}, target interface{}, token string, client *http.Client, timeout time.Duration) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	url := endpointURL(baseURL, path)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Connection", "Keep-Alive")
	req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	req.Header.Set("Accept-Charset", "application/json;charset=UTF-8")
	if strings.TrimSpace(token) != "" {
		req.Header.Set(protocol.ExecutorAccessTokenHeader, token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("xxl-job remoting error(%s), for url : %s", err.Error(), url)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("xxl-job remoting fail, StatusCode(%d) invalid. for url : %s", resp.StatusCode, url)
	}
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(responseBody, target); err != nil {
		return fmt.Errorf("xxl-job remoting (url=%s) response content invalid(%s).", url, string(responseBody))
	}
	return nil
}

func endpointURL(baseURL string, path string) string {
	return strings.TrimRight(strings.TrimSpace(baseURL), "/") + "/" + strings.TrimLeft(path, "/")
}
