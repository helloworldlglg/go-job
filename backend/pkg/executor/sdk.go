package executor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	protocolclient "github.com/qingfang/go-job/backend/pkg/client"
	"github.com/qingfang/go-job/backend/pkg/protocol"
)

// SDK exposes the admin/executor protocol as a reusable Go client surface.
type SDK struct {
	adminClients   []protocolclient.AdminClient
	executorClient protocolclient.ExecutorClient
}

type Config struct {
	AdminURL       string
	ExecutorURL    string
	Token          string
	TimeoutSeconds int
	HTTPClient     *http.Client
}

type RegistryLoopConfig struct {
	AppName    string
	Address    string
	Interval   time.Duration
	Logger     *slog.Logger
	HTTPClient *http.Client
}

type RegistryConfig struct {
	AppName    string
	Address    string
	Logger     *slog.Logger
	HTTPClient *http.Client
}

type adminCallbackAttempt struct {
	BaseURL string
	Ret     *protocol.ReturnT
	Err     error
}

func New(config Config) SDK {
	adminURLs := splitBaseURLs(config.AdminURL)
	executorURL := strings.TrimSpace(config.ExecutorURL)
	if len(adminURLs) == 0 {
		adminURLs = splitBaseURLs(executorURL)
	}
	if executorURL == "" && len(adminURLs) > 0 {
		executorURL = adminURLs[0]
	}
	client := config.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: remotingTimeout(config.TimeoutSeconds)}
	}
	return SDK{
		adminClients: newAdminClients(adminURLs, config.Token, client),
		executorClient: protocolclient.ExecutorClient{
			BaseURL: strings.TrimRight(executorURL, "/"),
			Token:   config.Token,
			Client:  client,
		},
	}
}

func (s SDK) Run(param protocol.TriggerParam) (*protocol.ReturnT, error) {
	return s.executorClient.Run(param)
}

func (s SDK) Beat() (*protocol.ReturnT, error) {
	return s.executorClient.Beat()
}

func (s SDK) IdleBeat(param protocol.IdleBeatParam) (*protocol.ReturnT, error) {
	return s.executorClient.IdleBeat(param)
}

func (s SDK) Kill(param protocol.KillParam) (*protocol.ReturnT, error) {
	return s.executorClient.Kill(param)
}

func (s SDK) Log(param protocol.LogParam) (*protocol.LogResult, error) {
	return s.executorClient.Log(param)
}

func (s SDK) LogReturn(param protocol.LogParam) (*protocol.LogReturnT, error) {
	return s.executorClient.LogReturn(param)
}

func (s SDK) Registry(param protocol.RegistryParam) (*protocol.ReturnT, error) {
	ret, _, err := callAdminReturnT(s.adminClients, func(client protocolclient.AdminClient) (*protocol.ReturnT, error) {
		return client.Registry(param)
	})
	return ret, err
}

func (s SDK) RegistryRemove(param protocol.RegistryParam) (*protocol.ReturnT, error) {
	ret, _, err := callAdminReturnT(s.adminClients, func(client protocolclient.AdminClient) (*protocol.ReturnT, error) {
		return client.RegistryRemove(param)
	})
	return ret, err
}

func (s SDK) Callback(params []protocol.HandleCallbackParam) (*protocol.ReturnT, error) {
	ret, _, err := callAdminReturnT(s.adminClients, func(client protocolclient.AdminClient) (*protocol.ReturnT, error) {
		return client.Callback(params)
	})
	return ret, err
}

func (s SDK) callbackAttempts(params []protocol.HandleCallbackParam) []adminCallbackAttempt {
	return callbackAdminAttempts(s.adminClients, params)
}

func (s SDK) Register(config RegistryConfig) {
	appName := strings.TrimSpace(config.AppName)
	address := normalizeRegistryAddress(config.Address)
	clients := s.adminClientsWithHTTPClient(config.HTTPClient)
	if len(clients) == 0 || appName == "" || address == "" {
		return
	}
	logger := config.Logger
	if logger == nil {
		logger = slog.Default()
	}
	registerExecutorOnce(clients, appName, address, logger)
}

func (s SDK) Unregister(config RegistryConfig) {
	appName := strings.TrimSpace(config.AppName)
	address := normalizeRegistryAddress(config.Address)
	clients := s.adminClientsWithHTTPClient(config.HTTPClient)
	if len(clients) == 0 || appName == "" || address == "" {
		return
	}
	logger := config.Logger
	if logger == nil {
		logger = slog.Default()
	}
	unregisterExecutorOnce(clients, appName, address, logger)
}

func (s SDK) StartRegistryLoop(ctx context.Context, config RegistryLoopConfig) {
	appName := strings.TrimSpace(config.AppName)
	address := normalizeRegistryAddress(config.Address)
	clients := s.adminClientsWithHTTPClient(config.HTTPClient)
	if len(clients) == 0 || appName == "" || address == "" {
		return
	}
	interval := config.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	logger := config.Logger
	if logger == nil {
		logger = slog.Default()
	}
	go func() {
		defer unregisterExecutorOnce(clients, appName, address, logger)
		registerExecutorOnce(clients, appName, address, logger)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				registerExecutorOnce(clients, appName, address, logger)
			}
		}
	}()
}

func (s SDK) adminClientsWithHTTPClient(client *http.Client) []protocolclient.AdminClient {
	if client == nil {
		return s.adminClients
	}
	clients := make([]protocolclient.AdminClient, len(s.adminClients))
	copy(clients, s.adminClients)
	for i := range clients {
		clients[i].Client = client
	}
	return clients
}

func registerExecutorOnce(clients []protocolclient.AdminClient, appName string, address string, logger *slog.Logger) {
	ret, baseURL, err := callAdminReturnT(clients, func(client protocolclient.AdminClient) (*protocol.ReturnT, error) {
		return client.Registry(protocol.RegistryParam{
			RegistryGroup: "EXECUTOR",
			RegistryKey:   appName,
			RegistryValue: address,
		})
	})
	if err != nil {
		logger.Warn("执行器注册失败", "err", err, "baseURL", baseURL, "appName", appName, "address", address)
		return
	}
	if ret.Code != 200 {
		logger.Warn("执行器注册返回非成功", "code", ret.Code, "msg", ret.Msg, "baseURL", baseURL, "appName", appName, "address", address)
	}
}

func unregisterExecutorOnce(clients []protocolclient.AdminClient, appName string, address string, logger *slog.Logger) {
	ret, baseURL, err := callAdminReturnT(clients, func(client protocolclient.AdminClient) (*protocol.ReturnT, error) {
		return client.RegistryRemove(protocol.RegistryParam{
			RegistryGroup: "EXECUTOR",
			RegistryKey:   appName,
			RegistryValue: address,
		})
	})
	if err != nil {
		logger.Warn("执行器反注册失败", "err", err, "baseURL", baseURL, "appName", appName, "address", address)
		return
	}
	if ret.Code != 200 {
		logger.Warn("执行器反注册返回非成功", "code", ret.Code, "msg", ret.Msg, "baseURL", baseURL, "appName", appName, "address", address)
	}
}

func callbackAdminAttempts(clients []protocolclient.AdminClient, params []protocol.HandleCallbackParam) []adminCallbackAttempt {
	if len(clients) == 0 {
		return []adminCallbackAttempt{{
			Err: errors.New("executor SDK admin URL is empty"),
		}}
	}
	attempts := make([]adminCallbackAttempt, 0, len(clients))
	for _, client := range clients {
		ret, err := client.Callback(params)
		if err != nil {
			attempts = append(attempts, adminCallbackAttempt{
				BaseURL: client.BaseURL,
				Err:     fmt.Errorf("admin %q: %w", client.BaseURL, err),
			})
			continue
		}
		if ret == nil {
			attempts = append(attempts, adminCallbackAttempt{
				BaseURL: client.BaseURL,
				Err:     fmt.Errorf("admin %q: empty response", client.BaseURL),
			})
			continue
		}
		attempts = append(attempts, adminCallbackAttempt{
			BaseURL: client.BaseURL,
			Ret:     ret,
		})
		if ret.Code == 200 {
			break
		}
	}
	return attempts
}

func callAdminReturnT(clients []protocolclient.AdminClient, call func(protocolclient.AdminClient) (*protocol.ReturnT, error)) (*protocol.ReturnT, string, error) {
	if len(clients) == 0 {
		return nil, "", errors.New("executor SDK admin URL is empty")
	}
	var lastRet *protocol.ReturnT
	var lastBaseURL string
	var lastErr error
	for _, client := range clients {
		ret, err := call(client)
		if err != nil {
			lastRet = nil
			lastBaseURL = client.BaseURL
			lastErr = fmt.Errorf("admin %q: %w", client.BaseURL, err)
			continue
		}
		if ret == nil {
			lastRet = nil
			lastBaseURL = client.BaseURL
			lastErr = fmt.Errorf("admin %q: empty response", client.BaseURL)
			continue
		}
		if len(clients) == 1 || ret.Code == 200 {
			return ret, client.BaseURL, nil
		}
		lastRet = ret
		lastBaseURL = client.BaseURL
		lastErr = nil
	}
	if lastRet != nil {
		return lastRet, lastBaseURL, nil
	}
	if lastErr != nil {
		return nil, lastBaseURL, lastErr
	}
	return nil, "", errors.New("executor SDK admin request failed without response")
}

func newAdminClients(baseURLs []string, token string, client *http.Client) []protocolclient.AdminClient {
	clients := make([]protocolclient.AdminClient, 0, len(baseURLs))
	for _, baseURL := range baseURLs {
		clients = append(clients, protocolclient.AdminClient{
			BaseURL: baseURL,
			Token:   token,
			Client:  client,
		})
	}
	return clients
}

func splitBaseURLs(raw string) []string {
	parts := strings.Split(raw, ",")
	baseURLs := make([]string, 0, len(parts))
	for _, part := range parts {
		baseURL := strings.TrimRight(strings.TrimSpace(part), "/")
		if baseURL != "" {
			baseURLs = append(baseURLs, baseURL)
		}
	}
	return baseURLs
}

func normalizeRegistryAddress(addr string) string {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return normalizeRegistryURL(trimmed)
	}
	if strings.HasPrefix(trimmed, ":") {
		return normalizeRegistryURL("http://" + net.JoinHostPort(defaultRegistryHost(), strings.TrimPrefix(trimmed, ":")))
	}
	if strings.Contains(trimmed, "://") {
		return trimmed
	}
	if host, port, err := net.SplitHostPort(trimmed); err == nil {
		if isUnspecifiedRegistryHost(host) {
			host = defaultRegistryHost()
		}
		return normalizeRegistryURL("http://" + net.JoinHostPort(host, port))
	}
	return normalizeRegistryURL("http://" + trimmed)
}

func registryAddressForBind(bindAddr string, boundAddr net.Addr) string {
	if tcpAddr, ok := boundAddr.(*net.TCPAddr); ok && tcpAddr.Port > 0 {
		host := registryHostFromBind(bindAddr)
		if isUnspecifiedRegistryHost(host) {
			host = defaultRegistryHost()
		}
		return normalizeRegistryURL("http://" + net.JoinHostPort(host, strconv.Itoa(tcpAddr.Port)))
	}
	return normalizeRegistryAddress(bindAddr)
}

func registryHostFromBind(bindAddr string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(bindAddr))
	if err == nil {
		return host
	}
	return ""
}

func isUnspecifiedRegistryHost(host string) bool {
	trimmed := strings.Trim(strings.TrimSpace(host), "[]")
	if trimmed == "" || trimmed == "*" {
		return true
	}
	ip := net.ParseIP(trimmed)
	return ip != nil && ip.IsUnspecified()
}

func defaultRegistryHost() string {
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipNet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
				continue
			}
			return ip.String()
		}
	}
	return "127.0.0.1"
}

func normalizeRegistryURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return trimmed
	}
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	return parsed.String()
}

func remotingTimeout(timeoutSeconds int) time.Duration {
	if timeoutSeconds < 1 || timeoutSeconds > 10 {
		timeoutSeconds = 3
	}
	return time.Duration(timeoutSeconds) * time.Second
}
