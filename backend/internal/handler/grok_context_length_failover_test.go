//go:build unit

package handler

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const testGrokInputTooLargeBody = `{"code":"invalid-argument","error":"Failed to start sampling: [input_too_large] The prompt is too long for this model’s context window (612345 tokens > 500000 tokens)"}`

type grokContextFailoverUpstream struct {
	service.HTTPUpstream
	mu   sync.Mutex
	hits []int64
}

func (u *grokContextFailoverUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	if req.Body != nil {
		_, _ = io.ReadAll(req.Body)
	}
	u.mu.Lock()
	u.hits = append(u.hits, accountID)
	u.mu.Unlock()

	if accountID == 601 || accountID == 602 {
		return &http.Response{
			StatusCode: http.StatusBadRequest,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(testGrokInputTooLargeBody)),
		}, nil
	}
	if strings.Contains(req.URL.Path, "/messages") {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(
				`{"id":"msg_deepseek","type":"message","role":"assistant","model":"deepseek-flash","content":[{"type":"text","text":"ok from deepseek"}],"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":5}}`,
			)),
		}, nil
	}
	if strings.Contains(req.URL.Path, "/chat/completions") {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(
				`{"id":"chatcmpl_deepseek","object":"chat.completion","model":"deepseek-flash","choices":[{"index":0,"message":{"role":"assistant","content":"ok from deepseek"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`,
			)),
		}, nil
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body: io.NopCloser(strings.NewReader(
			`{"id":"resp_deepseek","object":"response","model":"deepseek-flash","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok from deepseek"}]}],"usage":{"input_tokens":10,"output_tokens":5}}`,
		)),
	}, nil
}

func (u *grokContextFailoverUpstream) accountHits() []int64 {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]int64(nil), u.hits...)
}

func newGrokContextFailoverTestHandler(
	t *testing.T,
	groupPlatform string,
	candidatePlatforms []string,
	deepSeekSchedulable bool,
) (*OpenAIGatewayHandler, *grokCredentialHandlerRepo, *grokContextFailoverUpstream, *gin.Engine, func()) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	groupID := int64(9020)
	expiresAt := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	accounts := []service.Account{
		{
			ID: 601, Name: "grok-1", Platform: service.PlatformGrok, Type: service.AccountTypeOAuth,
			Status: service.StatusActive, Schedulable: true, Concurrency: 10, Priority: 1,
			Credentials: map[string]any{
				"access_token": "grok-access-1", "refresh_token": "grok-refresh-1", "expires_at": expiresAt,
				"model_mapping": map[string]any{"deepseek-flash": "grok-4.7"},
			},
		},
		{
			ID: 602, Name: "grok-2", Platform: service.PlatformGrok, Type: service.AccountTypeOAuth,
			Status: service.StatusActive, Schedulable: true, Concurrency: 10, Priority: 1,
			Credentials: map[string]any{
				"access_token": "grok-access-2", "refresh_token": "grok-refresh-2", "expires_at": expiresAt,
				"model_mapping": map[string]any{"deepseek-flash": "grok-4.7"},
			},
		},
		{
			ID: 603, Name: "deepseek-official", Platform: service.PlatformDeepseek, Type: service.AccountTypeAPIKey,
			Status: service.StatusActive, Schedulable: deepSeekSchedulable, Concurrency: 25, Priority: 10,
			Credentials: map[string]any{
				"api_key":      "deepseek-test-key",
				"base_url":     "https://api.deepseek.com",
				"api_protocol": "adaptive",
			},
		},
	}

	repo := &grokCredentialHandlerRepo{accounts: accounts, missingOnGet: map[int64]bool{}}
	tokenCache := &grokCredentialHandlerTokenCache{}
	provider := service.NewGrokTokenProvider(repo, tokenCache)
	upstream := &grokContextFailoverUpstream{}

	cfg := &config.Config{RunMode: config.RunModeSimple}
	cfg.Gateway.MaxAccountSwitches = 3
	billingCache := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	gateway := service.NewOpenAIGatewayService(
		repo, nil, nil, nil, nil, nil, nil, cfg, nil, nil,
		service.NewBillingService(cfg, nil), nil, billingCache, upstream,
		&service.DeferredService{}, nil, provider, nil, nil, nil, nil, nil,
	)
	cache := &concurrencyCacheMock{
		acquireUserSlotFn:    func(context.Context, int64, int, string) (bool, error) { return true, nil },
		acquireAccountSlotFn: func(context.Context, int64, int, string) (bool, error) { return true, nil },
	}
	h := NewOpenAIGatewayHandler(gateway, service.NewConcurrencyService(cache), billingCache, &service.APIKeyService{}, nil, nil, nil, nil, cfg)
	apiKey := &service.APIKey{
		ID: 9021, GroupID: &groupID,
		User:  &service.User{ID: 9022, Status: service.StatusActive},
		Group: &service.Group{ID: groupID, Platform: groupPlatform, Status: service.StatusActive},
	}

	router := gin.New()
	router.Use(func(c *gin.Context) {
		if len(candidatePlatforms) > 0 {
			c.Request = c.Request.WithContext(service.WithCompositeCandidatePlatforms(c.Request.Context(), candidatePlatforms))
		}
		c.Set(string(middleware.ContextKeyAPIKey), apiKey)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: apiKey.User.ID, Concurrency: 10})
		c.Next()
	})
	router.POST("/v1/responses", h.Responses)
	router.POST("/v1/chat/completions", h.ChatCompletions)
	router.POST("/v1/messages", h.Messages)

	cleanup := func() {
		billingCache.Stop()
	}
	return h, repo, upstream, router, cleanup
}

func assertNoGrokAccountMutations(t *testing.T, repo *grokCredentialHandlerRepo) {
	t.Helper()
	require.Empty(t, repo.errorIDs())
	require.Empty(t, repo.rateLimitedAccountIDs())
	repo.mu.Lock()
	tempIDs := append([]int64(nil), repo.setTempIDs...)
	repo.mu.Unlock()
	require.Empty(t, tempIDs)
}

func TestCompositePoolGrokContextLengthFailover(t *testing.T) {
	t.Run("responses fails over directly from Grok to DeepSeek without trying sibling Grok", func(t *testing.T) {
		h, repo, upstream, router, cleanup := newGrokContextFailoverTestHandler(
			t, service.PlatformComposite, []string{service.PlatformDeepseek, service.PlatformGrok}, true,
		)
		defer cleanup()

		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewBufferString(`{"model":"deepseek-flash","input":"oversized prompt","stream":false}`))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(recorder, req)

		require.Equal(t, http.StatusOK, recorder.Code, "body=%s hits=%v", recorder.Body.String(), upstream.accountHits())
		require.Contains(t, recorder.Body.String(), "ok from deepseek")

		hits := upstream.accountHits()
		require.Len(t, hits, 2, "must try one Grok account then jump directly to DeepSeek, skipping sibling Grok: %v", hits)
		require.True(t, hits[0] == 601 || hits[0] == 602, "first hit should be Grok, got %v", hits)
		require.Equal(t, int64(603), hits[1], "second hit should be DeepSeek, got %v", hits)

		assertNoGrokAccountMutations(t, repo)
		require.Zero(t, h.gatewayService.SnapshotOpenAIAccountSchedulerMetrics().RuntimeStatsAccountCount,
			"Grok context_length_exceeded failover must not penalize account scheduler health")
	})

	t.Run("chat completions fails over directly from Grok to DeepSeek without trying sibling Grok", func(t *testing.T) {
		_, repo, upstream, router, cleanup := newGrokContextFailoverTestHandler(
			t, service.PlatformComposite, []string{service.PlatformDeepseek, service.PlatformGrok}, true,
		)
		defer cleanup()

		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"deepseek-flash","messages":[{"role":"user","content":"oversized prompt"}],"stream":false}`))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(recorder, req)

		require.Equal(t, http.StatusOK, recorder.Code, "body=%s hits=%v", recorder.Body.String(), upstream.accountHits())
		require.Contains(t, recorder.Body.String(), "ok from deepseek")

		hits := upstream.accountHits()
		require.Len(t, hits, 2, "hits=%v", hits)
		require.True(t, hits[0] == 601 || hits[0] == 602, "hits=%v", hits)
		require.Equal(t, int64(603), hits[1], "hits=%v", hits)
		assertNoGrokAccountMutations(t, repo)
	})

	t.Run("messages fails over directly from Grok to DeepSeek without trying sibling Grok", func(t *testing.T) {
		_, repo, upstream, router, cleanup := newGrokContextFailoverTestHandler(
			t, service.PlatformComposite, []string{service.PlatformDeepseek, service.PlatformGrok}, true,
		)
		defer cleanup()

		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewBufferString(`{"model":"deepseek-flash","max_tokens":64,"messages":[{"role":"user","content":"oversized prompt"}],"stream":false}`))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(recorder, req)

		require.Equal(t, http.StatusOK, recorder.Code, "body=%s hits=%v", recorder.Body.String(), upstream.accountHits())
		require.Contains(t, recorder.Body.String(), "ok from deepseek")

		hits := upstream.accountHits()
		require.Len(t, hits, 2, "hits=%v", hits)
		require.True(t, hits[0] == 601 || hits[0] == 602, "hits=%v", hits)
		require.Equal(t, int64(603), hits[1], "hits=%v", hits)
		assertNoGrokAccountMutations(t, repo)
	})

	t.Run("exhausted when DeepSeek unavailable skips sibling Grok and returns 400 context_length_exceeded", func(t *testing.T) {
		_, repo, upstream, router, cleanup := newGrokContextFailoverTestHandler(
			t, service.PlatformComposite, []string{service.PlatformDeepseek, service.PlatformGrok}, false,
		)
		defer cleanup()

		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewBufferString(`{"model":"deepseek-flash","input":"oversized prompt","stream":false}`))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(recorder, req)

		require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
		require.Equal(t, "invalid_request_error", gjson.Get(recorder.Body.String(), "error.type").String())
		require.Equal(t, "context_length_exceeded", gjson.Get(recorder.Body.String(), "error.code").String())
		require.Equal(t, "The prompt is too long for this model's context window (612345 tokens > 500000 tokens)", gjson.Get(recorder.Body.String(), "error.message").String())
		require.Equal(t, "500000", recorder.Header().Get(service.GrokContextWindowHeader))

		hits := upstream.accountHits()
		require.Len(t, hits, 1, "sibling Grok must be skipped when Grok platform is denied: %v", hits)
		assertNoGrokAccountMutations(t, repo)
	})

	t.Run("single-platform Grok group returns 400 directly without failover", func(t *testing.T) {
		_, repo, upstream, router, cleanup := newGrokContextFailoverTestHandler(
			t, service.PlatformGrok, nil, true,
		)
		defer cleanup()

		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewBufferString(`{"model":"deepseek-flash","input":"oversized prompt","stream":false}`))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(recorder, req)

		require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
		require.Equal(t, "invalid_request_error", gjson.Get(recorder.Body.String(), "error.type").String())
		require.Equal(t, "context_length_exceeded", gjson.Get(recorder.Body.String(), "error.code").String())
		require.Equal(t, "500000", recorder.Header().Get(service.GrokContextWindowHeader))
		require.Len(t, upstream.accountHits(), 1)
		assertNoGrokAccountMutations(t, repo)
	})
}

func TestGrokContextLengthFailoverExhaustedHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	failoverErr := &service.UpstreamFailoverError{
		StatusCode:       http.StatusBadRequest,
		ResponseHeaders:  http.Header{service.GrokContextWindowHeader: []string{"500000"}},
		Stage:            service.GatewayFailureStageRequestCompatibility,
		Scope:            service.GatewayFailureScopeProvider,
		Reason:           service.GrokContextLengthExceededReason,
		ClientStatusCode: http.StatusBadRequest,
		ClientMessage:    "The prompt is too long for this model's context window (612345 tokens > 500000 tokens)",
	}

	t.Run("openai_gateway_handler", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		(&OpenAIGatewayHandler{}).handleFailoverExhausted(c, failoverErr, false)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Equal(t, "invalid_request_error", gjson.Get(rec.Body.String(), "error.type").String())
		require.Equal(t, "context_length_exceeded", gjson.Get(rec.Body.String(), "error.code").String())
		require.Equal(t, failoverErr.ClientMessage, gjson.Get(rec.Body.String(), "error.message").String())
		require.Equal(t, "500000", rec.Header().Get(service.GrokContextWindowHeader))
	})

	t.Run("openai_gateway_handler_anthropic", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		(&OpenAIGatewayHandler{}).handleAnthropicFailoverExhausted(c, failoverErr, false)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Equal(t, "error", gjson.Get(rec.Body.String(), "type").String())
		require.Equal(t, "invalid_request_error", gjson.Get(rec.Body.String(), "error.type").String())
		require.Equal(t, failoverErr.ClientMessage, gjson.Get(rec.Body.String(), "error.message").String())
		require.Equal(t, "500000", rec.Header().Get(service.GrokContextWindowHeader))
	})

	t.Run("generic_gateway_handler", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		(&GatewayHandler{}).handleFailoverExhausted(c, failoverErr, service.PlatformGrok, false)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Equal(t, "error", gjson.Get(rec.Body.String(), "type").String())
		require.Equal(t, "invalid_request_error", gjson.Get(rec.Body.String(), "error.type").String())
		require.Equal(t, failoverErr.ClientMessage, gjson.Get(rec.Body.String(), "error.message").String())
		require.Equal(t, "500000", rec.Header().Get(service.GrokContextWindowHeader))
	})
}
