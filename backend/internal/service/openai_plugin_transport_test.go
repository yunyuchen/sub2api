//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/stretchr/testify/require"
)

type captureBrowserTLSUpstream struct {
	lastReq *http.Request
}

func (u *captureBrowserTLSUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.lastReq = req
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader("")),
	}, nil
}

func (u *captureBrowserTLSUpstream) DoWithTLS(req *http.Request, proxyURL string, accountID int64, accountConcurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxyURL, accountID, accountConcurrency)
}

func TestDoOpenAIUpstream_SetsBrowserTLSFingerprintOnlyForOAuth(t *testing.T) {
	tests := []struct {
		name    string
		account *Account
		wantFP  bool
	}{
		{
			name:    "openai oauth enables browser TLS fingerprint",
			account: &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Concurrency: 1},
			wantFP:  true,
		},
		{
			name:    "grok oauth enables browser TLS fingerprint",
			account: &Account{ID: 2, Platform: PlatformGrok, Type: AccountTypeOAuth, Concurrency: 1},
			wantFP:  true,
		},
		{
			name:    "openai apikey keeps default transport",
			account: &Account{ID: 3, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Concurrency: 1},
			wantFP:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			upstream := &captureBrowserTLSUpstream{}
			svc := &OpenAIGatewayService{httpUpstream: upstream}

			req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://chatgpt.com/backend-api/codex/responses", strings.NewReader(`{}`))
			require.NoError(t, err)

			resp, err := svc.doOpenAIUpstream(req, "socks5://127.0.0.1:1080", tc.account)
			require.NoError(t, err)
			_ = resp.Body.Close()

			require.Same(t, req, upstream.lastReq, "must preserve *http.Request pointer identity for callers")
			require.Equal(t, tc.wantFP, HTTPUpstreamBrowserTLSFingerprint(upstream.lastReq.Context()))
		})
	}
}

func TestDoOpenAIAccountTestUpstream_SetsBrowserTLSFingerprintOnlyForOAuth(t *testing.T) {
	upstream := &captureBrowserTLSUpstream{}
	svc := &AccountTestService{httpUpstream: upstream}

	oauthReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://chatgpt.com/backend-api/codex/responses", strings.NewReader(`{}`))
	require.NoError(t, err)
	resp, err := svc.doOpenAIAccountTestUpstream(oauthReq, "socks5://127.0.0.1:1080", &Account{ID: 10, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Concurrency: 1}, false)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Same(t, oauthReq, upstream.lastReq)
	require.True(t, HTTPUpstreamBrowserTLSFingerprint(upstream.lastReq.Context()))

	apiKeyReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://api.openai.com/v1/responses", strings.NewReader(`{}`))
	require.NoError(t, err)
	resp, err = svc.doOpenAIAccountTestUpstream(apiKeyReq, "socks5://127.0.0.1:1080", &Account{ID: 11, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Concurrency: 1}, false)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Same(t, apiKeyReq, upstream.lastReq)
	require.False(t, HTTPUpstreamBrowserTLSFingerprint(upstream.lastReq.Context()))
}
