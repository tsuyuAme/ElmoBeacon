package request

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/pkg/errors"
	"golang.org/x/sys/windows/registry"
)

// 代理模式常量，与前端设置界面保持一致。
const (
	ProxyModeSystem = "system" // 跟随 Windows 系统代理（默认，兼容旧行为）
	ProxyModeDirect = "direct" // 强制直连，不走任何代理
	ProxyModeCustom = "custom" // 使用用户自定义的代理地址
)

const (
	// apiTimeout API 请求（拉取抽卡记录等）的总超时。
	// 旧版为 10s：走代理链路时每次请求都要重新握手，极易误报网络错误，放宽到 30s。
	apiTimeout = 30 * time.Second
)

var (
	// ErrInvalidProxyURL 自定义代理地址不合法。
	ErrInvalidProxyURL = errors.New("invalid proxy url")
	// ErrInvalidProxyMode 代理模式不合法。
	ErrInvalidProxyMode = errors.New("invalid proxy mode")
)

var (
	proxyMu        sync.RWMutex
	proxyMode      = ProxyModeSystem
	proxyCustomURL *url.URL
	apiClient      = newAPIClient(nil)
	downloadClient = newDownloadClient(nil)
)

// ConfigureProxy 设置全局代理模式并重建共享的 HTTP 客户端。
// customURL 仅在 mode == ProxyModeCustom 时生效，支持 http/https/socks5。
func ConfigureProxy(mode, customURL string) error {
	var parsed *url.URL
	switch mode {
	case ProxyModeSystem, ProxyModeDirect:
	case ProxyModeCustom:
		trimmed := strings.TrimSpace(customURL)
		if trimmed == "" {
			return ErrInvalidProxyURL
		}
		u, err := url.Parse(trimmed)
		if err != nil || u.Host == "" {
			return ErrInvalidProxyURL
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https", "socks5":
		default:
			return ErrInvalidProxyURL
		}
		parsed = u
	default:
		return ErrInvalidProxyMode
	}

	proxyMu.Lock()
	defer proxyMu.Unlock()
	proxyMode = mode
	proxyCustomURL = parsed
	apiClient = newAPIClient(parsed)
	downloadClient = newDownloadClient(parsed)
	return nil
}

// CurrentProxyMode 返回当前生效的代理模式与自定义代理地址（未设置时为空）。
func CurrentProxyMode() (string, string) {
	proxyMu.RLock()
	defer proxyMu.RUnlock()
	if proxyCustomURL != nil {
		return proxyMode, proxyCustomURL.String()
	}
	return proxyMode, ""
}

// UpstreamProxy 返回抓包代理级联转发应使用的上游代理：
// 跟随用户在设置中选择的模式（自定义 > 系统代理 > 直连）。
func UpstreamProxy() (*url.URL, error) {
	proxyMu.RLock()
	mode, custom := proxyMode, proxyCustomURL
	proxyMu.RUnlock()
	switch mode {
	case ProxyModeCustom:
		return custom, nil
	case ProxyModeDirect:
		return nil, nil
	default:
		return GetSystemProxy()
	}
}

// NewHttpClient 返回共享的 API 请求客户端（连接复用，总超时 30s）。
func NewHttpClient() (*http.Client, error) {
	proxyMu.RLock()
	defer proxyMu.RUnlock()
	return apiClient, nil
}

// NewDownloadClient 返回共享的大文件下载客户端（无总超时，按阶段限时）。
func NewDownloadClient() (*http.Client, error) {
	proxyMu.RLock()
	defer proxyMu.RUnlock()
	return downloadClient, nil
}

// resolveProxy 计算实际生效的代理地址。
func resolveProxy(custom *url.URL) func(*http.Request) (*url.URL, error) {
	if custom != nil {
		return http.ProxyURL(custom)
	}
	proxyURL, err := GetSystemProxy()
	if err != nil || proxyURL == nil {
		return nil
	}
	return http.ProxyURL(proxyURL)
}

func newAPIClient(custom *url.URL) *http.Client {
	transport := &http.Transport{
		Proxy:                 resolveProxy(custom),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}
	return &http.Client{Timeout: apiTimeout, Transport: transport}
}

func newDownloadClient(custom *url.URL) *http.Client {
	transport := &http.Transport{
		Proxy:                 resolveProxy(custom),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          8,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}
	return &http.Client{Transport: transport}
}

// parseProxyServer 处理 Windows 注册表中 ProxyServer 的两种格式：
//   - 简单格式: "127.0.0.1:8888"
//   - 扩展格式: "http=127.0.0.1:8888;https=127.0.0.1:8888"
func parseProxyServer(proxyServer string) string {
	// 不包含 '='，说明是简单格式，直接返回
	if !strings.Contains(proxyServer, "=") {
		return proxyServer
	}

	// 扩展格式：按 ';' 分割，按 '=' 拆分协议和地址
	// 优先取 http= 对应的地址，其次取 https=
	var httpAddr, httpsAddr string
	for _, part := range strings.Split(proxyServer, ";") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		protocol, addr := strings.ToLower(kv[0]), kv[1]
		switch protocol {
		case "http":
			httpAddr = addr
		case "https":
			httpsAddr = addr
		}
	}

	// HTTP 代理优先；HTTPS 代理作为 HTTP 隧道代理同样可用
	if httpAddr != "" {
		return httpAddr
	}
	if httpsAddr != "" {
		return httpsAddr
	}

	// 都没取到，兜底返回原始值
	return proxyServer
}

// GetSystemProxy 读取 Windows 当前用户的系统代理设置（若已启用）。
func GetSystemProxy() (*url.URL, error) {
	key, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return nil, err
	}
	defer key.Close()

	proxyEnable, _, err := key.GetIntegerValue("ProxyEnable")
	if err != nil {
		return nil, err
	}

	if proxyEnable == 1 {
		proxyServer, _, err := key.GetStringValue("ProxyServer")
		if err != nil {
			return nil, err
		}
		if proxyServer != "" {
			// 解析扩展格式，如 "http=127.0.0.1:8888;https=127.0.0.1:8888"
			proxyAddr := parseProxyServer(proxyServer)
			proxyURL, err := url.Parse("http://" + proxyAddr)
			if err != nil {
				return nil, err
			}
			return proxyURL, nil
		}
	}

	return nil, nil
}
