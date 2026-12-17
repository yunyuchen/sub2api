package tlsfingerprint

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	utls "github.com/refraction-networking/utls"
)

// SpecBuilder produces a fresh uTLS ClientHelloSpec per handshake so specs are
// never mutated or shared concurrently across handshakes.
type SpecBuilder func() (*utls.ClientHelloSpec, error)

// StdTLSConn wraps *utls.UConn and exposes standard crypto/tls.ConnectionState
// so HTTP/2 transports that inspect ConnectionState() work seamlessly.
type StdTLSConn struct {
	*utls.UConn
}

// ConnectionState converts utls.ConnectionState to crypto/tls.ConnectionState.
func (c *StdTLSConn) ConnectionState() tls.ConnectionState {
	cs := c.UConn.ConnectionState()
	return tls.ConnectionState{
		Version:                     cs.Version,
		HandshakeComplete:           cs.HandshakeComplete,
		DidResume:                   cs.DidResume,
		CipherSuite:                 cs.CipherSuite,
		NegotiatedProtocol:          cs.NegotiatedProtocol,
		NegotiatedProtocolIsMutual:  cs.NegotiatedProtocolIsMutual,
		ServerName:                  cs.ServerName,
		PeerCertificates:            cs.PeerCertificates,
		VerifiedChains:              cs.VerifiedChains,
		SignedCertificateTimestamps: cs.SignedCertificateTimestamps,
		OCSPResponse:                cs.OCSPResponse,
		TLSUnique:                   cs.TLSUnique,
	}
}

// BuildFirefoxSpec returns a fresh Firefox 120 ClientHelloSpec.
// When alpn is non-empty, the ALPN extension's protocols are replaced with a copy of alpn.
func BuildFirefoxSpec(alpn []string) (*utls.ClientHelloSpec, error) {
	spec, err := utls.UTLSIdToSpec(utls.HelloFirefox_120)
	if err != nil {
		return nil, fmt.Errorf("build firefox uTLS spec: %w", err)
	}
	if len(alpn) > 0 {
		protos := append([]string(nil), alpn...)
		for _, ext := range spec.Extensions {
			if alpnExt, ok := ext.(*utls.ALPNExtension); ok {
				alpnExt.AlpnProtocols = protos
			}
		}
	}
	return &spec, nil
}

// BuildFirefoxHTTP1Spec returns a fresh Firefox 120 ClientHelloSpec restricted
// to ALPN ["http/1.1"] (required for WebSocket HTTP/1.1 Upgrade and HTTP/1.1 fallback).
func BuildFirefoxHTTP1Spec() (*utls.ClientHelloSpec, error) {
	return BuildFirefoxSpec([]string{"http/1.1"})
}

// HandshakeWithSpec performs a uTLS handshake on plainConn using specBuilder.
// On failure, plainConn is closed and an error is returned.
func HandshakeWithSpec(ctx context.Context, plainConn net.Conn, addr string, specBuilder SpecBuilder) (*StdTLSConn, *tls.ConnectionState, error) {
	if specBuilder == nil {
		_ = plainConn.Close()
		return nil, nil, fmt.Errorf("uTLS spec builder is nil")
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	spec, err := specBuilder()
	if err != nil {
		_ = plainConn.Close()
		return nil, nil, err
	}
	uconn := utls.UClient(plainConn, &utls.Config{ServerName: host}, utls.HelloCustom)
	if err := uconn.ApplyPreset(spec); err != nil {
		_ = plainConn.Close()
		return nil, nil, fmt.Errorf("apply uTLS preset: %w", err)
	}
	if err := uconn.HandshakeContext(ctx); err != nil {
		_ = plainConn.Close()
		return nil, nil, fmt.Errorf("uTLS handshake failed: %w", err)
	}
	wrapped := &StdTLSConn{UConn: uconn}
	state := wrapped.ConnectionState()
	return wrapped, &state, nil
}

// ConfigureProxyTransport wires a uTLS DialTLSContext onto an *http.Transport
// for direct, HTTP, and SOCKS5/SOCKS5H connections. HTTPS proxies fall back to
// standard http.Transport proxy routing because a plaintext CONNECT cannot be
// emitted directly over an HTTPS proxy socket.
func ConfigureProxyTransport(transport *http.Transport, proxyURL *url.URL, specBuilder SpecBuilder) error {
	if transport == nil {
		return fmt.Errorf("transport is nil")
	}
	if specBuilder == nil {
		return fmt.Errorf("uTLS spec builder is nil")
	}
	if proxyURL == nil {
		baseDialer := newProxyBaseDialer().DialContext
		transport.ForceAttemptHTTP2 = false
		transport.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := baseDialer(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			tlsConn, _, err := HandshakeWithSpec(ctx, conn, addr, specBuilder)
			return tlsConn, err
		}
		return nil
	}

	scheme := strings.ToLower(proxyURL.Scheme)
	switch scheme {
	case "socks5", "socks5h":
		transport.ForceAttemptHTTP2 = false
		transport.Proxy = nil
		transport.DialContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
			return establishSOCKS5Tunnel(ctx, proxyURL, addr)
		}
		transport.DialTLSContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
			conn, err := establishSOCKS5Tunnel(ctx, proxyURL, addr)
			if err != nil {
				return nil, err
			}
			tlsConn, _, err := HandshakeWithSpec(ctx, conn, addr, specBuilder)
			return tlsConn, err
		}
		return nil
	case "http":
		transport.ForceAttemptHTTP2 = false
		// Route plain HTTP/WS requests through the HTTP proxy while letting
		// HTTPS/WSS requests hit DialTLSContext (CONNECT tunnel + uTLS).
		transport.Proxy = func(req *http.Request) (*url.URL, error) {
			if req != nil && req.URL != nil && strings.EqualFold(req.URL.Scheme, "http") {
				return proxyURL, nil
			}
			return nil, nil
		}
		transport.DialTLSContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
			conn, err := establishHTTPConnectTunnel(ctx, proxyURL, addr)
			if err != nil {
				return nil, err
			}
			tlsConn, _, err := HandshakeWithSpec(ctx, conn, addr, specBuilder)
			return tlsConn, err
		}
		return nil
	case "https":
		transport.Proxy = http.ProxyURL(proxyURL)
		return nil
	default:
		return fmt.Errorf("unsupported proxy scheme: %s", scheme)
	}
}
