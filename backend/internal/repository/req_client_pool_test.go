package repository

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/Wei-Shaw/sub2api/internal/pkg/servertiming"
	"github.com/imroc/req/v3"
	"github.com/stretchr/testify/require"
)

func forceHTTPVersion(t *testing.T, client *req.Client) string {
	t.Helper()
	transport := client.GetTransport()
	field := reflect.ValueOf(transport).Elem().FieldByName("forceHttpVersion")
	require.True(t, field.IsValid(), "forceHttpVersion field not found")
	require.True(t, field.CanAddr(), "forceHttpVersion field not addressable")
	return reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().String()
}

func TestGetSharedReqClient_ForceHTTP2SeparatesCache(t *testing.T) {
	sharedReqClients = sync.Map{}
	base := reqClientOptions{
		ProxyURL: "http://proxy.local:8080",
		Timeout:  time.Second,
	}
	clientDefault, err := getSharedReqClient(base)
	require.NoError(t, err)

	force := base
	force.ForceHTTP2 = true
	clientForce, err := getSharedReqClient(force)
	require.NoError(t, err)

	require.NotSame(t, clientDefault, clientForce)
	require.NotEqual(t, buildReqClientKey(base), buildReqClientKey(force))
}

func TestGetSharedReqClient_ReuseCachedClient(t *testing.T) {
	sharedReqClients = sync.Map{}
	opts := reqClientOptions{
		ProxyURL: "http://proxy.local:8080",
		Timeout:  2 * time.Second,
	}
	first, err := getSharedReqClient(opts)
	require.NoError(t, err)
	second, err := getSharedReqClient(opts)
	require.NoError(t, err)
	require.Same(t, first, second)
}

func TestGetSharedReqClient_IgnoresNonClientCache(t *testing.T) {
	sharedReqClients = sync.Map{}
	opts := reqClientOptions{
		ProxyURL: " http://proxy.local:8080 ",
		Timeout:  3 * time.Second,
	}
	key := buildReqClientKey(opts)
	sharedReqClients.Store(key, "invalid")

	client, err := getSharedReqClient(opts)
	require.NoError(t, err)

	require.NotNil(t, client)
	loaded, ok := sharedReqClients.Load(key)
	require.True(t, ok)
	require.IsType(t, "invalid", loaded)
}

func TestGetSharedReqClient_ImpersonateAndProxy(t *testing.T) {
	sharedReqClients = sync.Map{}
	opts := reqClientOptions{
		ProxyURL:    "  http://proxy.local:8080  ",
		Timeout:     4 * time.Second,
		Impersonate: true,
	}
	client, err := getSharedReqClient(opts)
	require.NoError(t, err)

	require.NotNil(t, client)
	require.Equal(t, "http://proxy.local:8080|4s|true|false", buildReqClientKey(opts))
}

func TestGetSharedReqClient_InvalidProxyURL(t *testing.T) {
	sharedReqClients = sync.Map{}
	opts := reqClientOptions{
		ProxyURL: "://missing-scheme",
		Timeout:  time.Second,
	}
	_, err := getSharedReqClient(opts)
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid proxy URL")
}

func TestGetSharedReqClient_ProxyURLMissingHost(t *testing.T) {
	sharedReqClients = sync.Map{}
	opts := reqClientOptions{
		ProxyURL: "http://",
		Timeout:  time.Second,
	}
	_, err := getSharedReqClient(opts)
	require.Error(t, err)
	require.Contains(t, err.Error(), "proxy URL missing host")
}

func TestCreateOpenAIReqClient_Timeout120Seconds(t *testing.T) {
	sharedReqClients = sync.Map{}
	client, err := createOpenAIReqClient("http://proxy.local:8080")
	require.NoError(t, err)
	require.Equal(t, 120*time.Second, client.GetClient().Timeout)
}

func TestCreateGeminiReqClient_ForceHTTP2Disabled(t *testing.T) {
	sharedReqClients = sync.Map{}
	client, err := createGeminiReqClient("http://proxy.local:8080")
	require.NoError(t, err)
	require.Equal(t, "", forceHTTPVersion(t, client))
}

func TestInstrumentReqClientRecordsDependency(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	collector := servertiming.New(time.Now())
	ctx := servertiming.WithCollector(context.Background(), collector)
	client := instrumentReqClient(req.C())
	response, err := client.R().SetContext(ctx).Get(server.URL)
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, response.StatusCode)

	header := collector.HeaderValue(time.Now(), "bypass")
	require.True(t, strings.Contains(header, "dep_http;dur="), header)
}

func TestGetSharedReqClient_ImpersonateUsesFirefoxFingerprint(t *testing.T) {
	sharedReqClients = sync.Map{}
	client, err := getSharedReqClient(reqClientOptions{Timeout: time.Second, Impersonate: true})
	require.NoError(t, err)
	// chatgpt.com 的 Cloudflare 会质询 req 内置的 Chrome/120 伪装，必须保持 Firefox 指纹。
	require.Contains(t, client.Headers.Get("User-Agent"), "Firefox/")
	require.NotContains(t, client.Headers.Get("User-Agent"), "Chrome/")
}

func TestGetSharedReqClient_DisablesCookieJarAndIsolatesConnections(t *testing.T) {
	sharedReqClients = sync.Map{}

	shared, err := getSharedReqClient(reqClientOptions{
		ProxyURL:    "socks5://127.0.0.1:1080",
		Timeout:     5 * time.Second,
		Impersonate: true,
	})
	require.NoError(t, err)
	require.Nil(t, shared.GetClient().Jar, "shared req client must disable cookie jar to avoid cross-account cookie leakage")
	require.True(t, shared.GetTransport().DisableKeepAlives, "account-agnostic shared client must disable keepalives")

	acc1, err := getSharedReqClient(reqClientOptions{
		ProxyURL:    "socks5://127.0.0.1:1080",
		Timeout:     5 * time.Second,
		Impersonate: true,
		AccountID:   101,
	})
	require.NoError(t, err)
	acc2, err := getSharedReqClient(reqClientOptions{
		ProxyURL:    "socks5://127.0.0.1:1080",
		Timeout:     5 * time.Second,
		Impersonate: true,
		AccountID:   102,
	})
	require.NoError(t, err)
	require.NotSame(t, acc1, acc2, "different account IDs must not share req client")
	require.Nil(t, acc1.GetClient().Jar)
	require.False(t, acc1.GetTransport().DisableKeepAlives, "account-scoped client may safely reuse keepalive connections")
}

func TestGetSharedReqClient_TLSFingerprintOnlyPreservesHeaders(t *testing.T) {
	sharedReqClients = sync.Map{}

	t.Run("grok keeps TLSFingerprintOnly without browser headers", func(t *testing.T) {
		plain, err := getSharedReqClient(reqClientOptions{
			ProxyURL: "socks5://127.0.0.1:1080",
			Timeout:  60 * time.Second,
		})
		require.NoError(t, err)

		client, err := createGrokReqClient("socks5://127.0.0.1:1080")
		require.NoError(t, err)
		require.NotSame(t, plain, client, "TLSFingerprintOnly client must not share cache entry with plain client")
		require.Nil(t, client.GetClient().Jar)
		require.True(t, client.GetTransport().DisableKeepAlives)
		require.Empty(t, client.Headers.Get("User-Agent"), "TLSFingerprintOnly must not overwrite User-Agent")
		require.Empty(t, client.Headers.Get("sec-fetch-mode"), "TLSFingerprintOnly must not inject browser sec-fetch headers")
	})

	t.Run("openai oauth avoids Firefox TLSFingerprintOnly while preserving cookie and keepalive isolation", func(t *testing.T) {
		plain, err := getSharedReqClient(reqClientOptions{
			ProxyURL: "socks5://127.0.0.1:1080",
			Timeout:  120 * time.Second,
		})
		require.NoError(t, err)

		client, err := createOpenAIReqClient("socks5://127.0.0.1:1080")
		require.NoError(t, err)
		require.Same(t, plain, client, "OpenAI OAuth req client must avoid Firefox TLS+H2 mismatch with codex_cli_rs headers")
		require.Nil(t, client.GetClient().Jar)
		require.True(t, client.GetTransport().DisableKeepAlives)
		require.Empty(t, client.Headers.Get("User-Agent"))
		require.Empty(t, client.Headers.Get("sec-fetch-mode"))
	})
}
