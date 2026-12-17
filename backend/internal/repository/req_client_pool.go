package repository

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/proxyurl"
	"github.com/Wei-Shaw/sub2api/internal/pkg/servertiming"

	"github.com/imroc/req/v3"
	"github.com/imroc/req/v3/http2"
	utls "github.com/refraction-networking/utls"
)

// reqClientOptions 定义 req 客户端的构建参数
type reqClientOptions struct {
	ProxyURL           string        // 代理 URL（支持 http/https/socks5）
	Timeout            time.Duration // 请求超时时间
	Impersonate        bool          // 是否模拟浏览器指纹（当前为 Firefox，Chrome 伪装会被 chatgpt.com 的 Cloudflare 质询）
	TLSFingerprintOnly bool          // 仅启用 Firefox TLS + HTTP/2 指纹，不注入浏览器 User-Agent / sec-fetch-* 头
	ForceHTTP2         bool          // 是否强制使用 HTTP/2
	AccountID          int64         // 可选账号 ID；>0 时按账号隔离缓存，为 0 时禁用 KeepAlive 防止同代理多账号复用底层连接
}

// sharedReqClients 存储按配置参数缓存的 req 客户端实例
//
// 性能优化说明：
// 原实现在每次 OAuth 刷新时都创建新的 req.Client：
// 1. claude_oauth_service.go: 每次刷新创建新客户端
// 2. openai_oauth_service.go: 每次刷新创建新客户端
// 3. gemini_oauth_client.go: 每次刷新创建新客户端
//
// 新实现使用 sync.Map 缓存客户端：
// 1. 相同配置（代理+超时+模拟设置）复用同一客户端
// 2. 复用底层连接池，减少 TLS 握手开销
// 3. LoadOrStore 保证并发安全，避免重复创建
var sharedReqClients sync.Map

// getSharedReqClient 获取共享的 req 客户端实例
// 性能优化：相同配置复用同一客户端，避免重复创建
func getSharedReqClient(opts reqClientOptions) (*req.Client, error) {
	key := buildReqClientKey(opts)
	if cached, ok := sharedReqClients.Load(key); ok {
		if c, ok := cached.(*req.Client); ok {
			return c, nil
		}
	}

	client := req.C().SetTimeout(opts.Timeout).SetCookieJar(nil)
	if opts.AccountID <= 0 {
		// 未按账号隔离的共享客户端（例如按 ProxyURL 复用的 OAuth 刷新/隐私检查客户端）
		// 禁用 KeepAlive，防止同代理下不同账号复用同一条底层 TCP/TLS/HTTP2 连接。
		client.GetTransport().DisableKeepAlives = true
	}
	if opts.ForceHTTP2 {
		client = client.EnableForceHTTP2()
	}
	if opts.Impersonate {
		// chatgpt.com 的 Cloudflare 会对 req 内置的 Chrome 伪装（UA 固定为 Chrome/120，
		// 与 sec-ch-ua 等 Client Hints 一起已明显过时）直接返回 403 cf-mitigated=challenge，
		// 导致 accounts/check、subscriptions、隐私设置等 backend-api 调用全部失败，
		// 订阅到期时间因此长期不更新（见 issue #4825）。Firefox 伪装的 UA/头部组合
		// 在同一出口 IP 下稳定通过，故改用 Firefox 指纹。
		client = client.ImpersonateFirefox()
	} else if opts.TLSFingerprintOnly {
		applyFirefoxTransportFingerprint(client)
	}
	trimmed, _, err := proxyurl.Parse(opts.ProxyURL)
	if err != nil {
		return nil, err
	}
	if trimmed != "" {
		client.SetProxyURL(trimmed)
	}
	client = instrumentReqClient(client)

	actual, _ := sharedReqClients.LoadOrStore(key, client)
	if c, ok := actual.(*req.Client); ok {
		return c, nil
	}
	return client, nil
}

func instrumentReqClient(client *req.Client) *req.Client {
	if client == nil {
		return nil
	}
	client.GetTransport().WrapRoundTripFunc(func(rt http.RoundTripper) req.HttpRoundTripFunc {
		timed := servertiming.WrapRoundTripper(rt)
		return timed.RoundTrip
	})
	return client
}

func buildReqClientKey(opts reqClientOptions) string {
	base := fmt.Sprintf("%s|%s|%t|%t",
		strings.TrimSpace(opts.ProxyURL),
		opts.Timeout.String(),
		opts.Impersonate,
		opts.ForceHTTP2,
	)
	if opts.TLSFingerprintOnly {
		base += "|tlsfp"
	}
	if opts.AccountID > 0 {
		base += fmt.Sprintf("|acc:%d", opts.AccountID)
	}
	return base
}

var (
	firefoxH2Settings = []http2.Setting{
		{ID: http2.SettingHeaderTableSize, Val: 65536},
		{ID: http2.SettingInitialWindowSize, Val: 131072},
		{ID: http2.SettingMaxFrameSize, Val: 16384},
	}
	firefoxH2PriorityFrames = []http2.PriorityFrame{
		{StreamID: 3, PriorityParam: http2.PriorityParam{StreamDep: 0, Exclusive: false, Weight: 200}},
		{StreamID: 5, PriorityParam: http2.PriorityParam{StreamDep: 0, Exclusive: false, Weight: 100}},
		{StreamID: 7, PriorityParam: http2.PriorityParam{StreamDep: 0, Exclusive: false, Weight: 0}},
		{StreamID: 9, PriorityParam: http2.PriorityParam{StreamDep: 7, Exclusive: false, Weight: 0}},
		{StreamID: 11, PriorityParam: http2.PriorityParam{StreamDep: 3, Exclusive: false, Weight: 0}},
		{StreamID: 13, PriorityParam: http2.PriorityParam{StreamDep: 0, Exclusive: false, Weight: 240}},
	}
	firefoxH2HeaderPriority = http2.PriorityParam{
		StreamDep: 13,
		Exclusive: false,
		Weight:    41,
	}
)

// applyFirefoxTransportFingerprint 仅在传输层应用 Firefox 120 的 uTLS 与 HTTP/2 指纹，
// 不修改 HTTP 请求头（保留 Codex / CLI 自身的 User-Agent 与协议头）。
func applyFirefoxTransportFingerprint(client *req.Client) {
	if client == nil {
		return
	}
	client.
		SetTLSFingerprint(utls.HelloFirefox_120).
		SetHTTP2SettingsFrame(firefoxH2Settings...).
		SetHTTP2ConnectionFlow(12517377).
		SetHTTP2PriorityFrames(firefoxH2PriorityFrames...).
		SetHTTP2HeaderPriority(firefoxH2HeaderPriority)
}

// CreatePrivacyReqClient creates an HTTP client for OpenAI privacy settings API
// This is exported for use by OpenAIPrivacyService
// Uses Chrome TLS fingerprint impersonation to bypass Cloudflare checks
func CreatePrivacyReqClient(proxyURL string) (*req.Client, error) {
	return getSharedReqClient(reqClientOptions{
		ProxyURL:    proxyURL,
		Timeout:     30 * time.Second,
		Impersonate: true, // Enable browser TLS fingerprint impersonation (Firefox, see getSharedReqClient)
	})
}
