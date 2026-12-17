package repository

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/imroc/req/v3"
	"github.com/stretchr/testify/require"
)

func TestHTTPUpstream_BrowserTLSFingerprintIsolatesCacheAndTransport(t *testing.T) {
	upstream := NewHTTPUpstream(&config.Config{}).(*httpUpstreamService)

	plainEntry, err := upstream.acquireClientWithProfile("socks5://127.0.0.1:1080", 42, 5, service.HTTPUpstreamProfileOpenAI)
	require.NoError(t, err)
	_, ok := plainEntry.client.Transport.(*http.Transport)
	require.True(t, ok, "default OpenAI client uses stdlib *http.Transport")

	browserEntry, err := upstream.acquireClientWithBrowserTLS("socks5://127.0.0.1:1080", 42, 5, service.HTTPUpstreamProfileOpenAI)
	require.NoError(t, err)
	_, ok = browserEntry.client.Transport.(*req.Transport)
	require.True(t, ok, "browser TLS client must use *req.Transport with uTLS + H2 fingerprint")
	require.NotSame(t, plainEntry.client, browserEntry.client, "browser TLS entry must be cached separately from plain entry")
	require.Nil(t, browserEntry.client.Jar, "upstream client must not attach a cookie jar")

	otherAccountEntry, err := upstream.acquireClientWithBrowserTLS("socks5://127.0.0.1:1080", 43, 5, service.HTTPUpstreamProfileOpenAI)
	require.NoError(t, err)
	require.NotSame(t, browserEntry.client, otherAccountEntry.client, "different accounts on the same proxy must have isolated browser TLS clients")
}

func TestBuildUpstreamTransportWithBrowserTLS_EmitsFirefoxHelloALPN(t *testing.T) {
	tests := []struct {
		name         string
		protocolMode string
		wantH2ALPN   bool
	}{
		{name: "h2 mode advertises h2", protocolMode: upstreamProtocolModeOpenAIH2, wantH2ALPN: true},
		{name: "h1 fallback strips h2", protocolMode: upstreamProtocolModeOpenAIH1Fallback, wantH2ALPN: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			defer func() { _ = ln.Close() }()

			captured := make(chan []byte, 1)
			go func() {
				conn, acceptErr := ln.Accept()
				if acceptErr != nil {
					return
				}
				defer func() { _ = conn.Close() }()
				_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
				buf := make([]byte, 4096)
				n, _ := conn.Read(buf)
				captured <- buf[:n]
			}()

			rt, err := buildUpstreamTransportWithBrowserTLS(defaultPoolSettings(&config.Config{}), nil, tt.protocolMode)
			require.NoError(t, err)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+ln.Addr().String()+"/backend-api/codex/responses", nil)
			require.NoError(t, err)
			request.Header.Set("User-Agent", "codex_cli_rs/0.177.3")

			client := &http.Client{Transport: rt}
			_, err = client.Do(request)
			require.Error(t, err)

			rawHello := <-captured
			require.Greater(t, len(rawHello), 64)
			require.Equal(t, byte(0x16), rawHello[0])
			require.Equal(t, byte(0x01), rawHello[5])
			require.Contains(t, string(rawHello), "http/1.1")
			if tt.wantH2ALPN {
				require.Contains(t, string(rawHello), "\x02h2")
			} else {
				require.NotContains(t, string(rawHello), "\x02h2")
			}
		})
	}
}
