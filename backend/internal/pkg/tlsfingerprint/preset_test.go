package tlsfingerprint

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"

	utls "github.com/refraction-networking/utls"
	"github.com/stretchr/testify/require"
)

func TestBuildFirefoxSpec_ALPNModes(t *testing.T) {
	h2Spec, err := BuildFirefoxSpec(nil)
	require.NoError(t, err)
	require.NotNil(t, h2Spec)

	var h2ALPN []string
	for _, ext := range h2Spec.Extensions {
		if alpn, ok := ext.(*utls.ALPNExtension); ok {
			h2ALPN = alpn.AlpnProtocols
		}
	}
	require.Contains(t, h2ALPN, "h2")
	require.Contains(t, h2ALPN, "http/1.1")

	h1Spec, err := BuildFirefoxHTTP1Spec()
	require.NoError(t, err)
	var h1ALPN []string
	for _, ext := range h1Spec.Extensions {
		if alpn, ok := ext.(*utls.ALPNExtension); ok {
			h1ALPN = alpn.AlpnProtocols
		}
	}
	require.Equal(t, []string{"http/1.1"}, h1ALPN)
}

func TestConfigureProxyTransport_Schemes(t *testing.T) {
	t.Run("direct", func(t *testing.T) {
		tr := &http.Transport{ForceAttemptHTTP2: true}
		require.NoError(t, ConfigureProxyTransport(tr, nil, BuildFirefoxHTTP1Spec))
		require.NotNil(t, tr.DialTLSContext)
		require.False(t, tr.ForceAttemptHTTP2)
	})

	t.Run("socks5h", func(t *testing.T) {
		u, _ := url.Parse("socks5h://127.0.0.1:1080")
		tr := &http.Transport{ForceAttemptHTTP2: true}
		require.NoError(t, ConfigureProxyTransport(tr, u, BuildFirefoxHTTP1Spec))
		require.NotNil(t, tr.DialTLSContext)
		require.NotNil(t, tr.DialContext)
		require.Nil(t, tr.Proxy)
		require.False(t, tr.ForceAttemptHTTP2)
	})

	t.Run("http proxy routes plain http and dials tls directly", func(t *testing.T) {
		u, _ := url.Parse("http://127.0.0.1:8080")
		tr := &http.Transport{ForceAttemptHTTP2: true}
		require.NoError(t, ConfigureProxyTransport(tr, u, BuildFirefoxHTTP1Spec))
		require.NotNil(t, tr.DialTLSContext)
		require.NotNil(t, tr.Proxy)
		require.False(t, tr.ForceAttemptHTTP2)

		httpReq, _ := http.NewRequest(http.MethodGet, "http://example.com", nil)
		p, err := tr.Proxy(httpReq)
		require.NoError(t, err)
		require.Equal(t, u, p)

		httpsReq, _ := http.NewRequest(http.MethodGet, "https://example.com", nil)
		p, err = tr.Proxy(httpsReq)
		require.NoError(t, err)
		require.Nil(t, p, "https requests must bypass Transport.Proxy so DialTLSContext runs")
	})

	t.Run("https proxy falls back to stdlib proxy", func(t *testing.T) {
		u, _ := url.Parse("https://proxy.example.com:8443")
		tr := &http.Transport{}
		require.NoError(t, ConfigureProxyTransport(tr, u, BuildFirefoxHTTP1Spec))
		require.Nil(t, tr.DialTLSContext)
		require.NotNil(t, tr.Proxy)
	})
}

func TestHandshakeWithSpec_EmitsFirefoxClientHello(t *testing.T) {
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

	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _, handshakeErr := HandshakeWithSpec(ctx, conn, "chatgpt.com:443", BuildFirefoxHTTP1Spec)
	require.Error(t, handshakeErr, "raw capture server closes after reading ClientHello")

	rawHello := <-captured
	require.Greater(t, len(rawHello), 64)
	// TLS record type 0x16 (Handshake) and handshake type 0x01 (ClientHello).
	require.Equal(t, byte(0x16), rawHello[0])
	require.Equal(t, byte(0x01), rawHello[5])
	require.Contains(t, string(rawHello), "chatgpt.com", "SNI must carry target hostname")
	require.Contains(t, string(rawHello), "http/1.1", "HTTP/1.1 ALPN must be present")
	require.NotContains(t, string(rawHello), "\x02h2", "h2 ALPN must be stripped for HTTP/1.1 spec")
}
