package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type grok403TestAccountRepo struct {
	AccountRepository
	tempUnschedCalls      int
	lastTempUnschedUntil  time.Time
	lastTempUnschedReason string
	rateLimitedCalls      int
	updateCalls           int
}

func (r *grok403TestAccountRepo) SetTempUnschedulable(_ context.Context, _ int64, until time.Time, reason string) error {
	r.tempUnschedCalls++
	r.lastTempUnschedUntil = until
	r.lastTempUnschedReason = reason
	return nil
}

func (r *grok403TestAccountRepo) SetRateLimited(_ context.Context, _ int64, _ time.Time) error {
	r.rateLimitedCalls++
	return nil
}

func (r *grok403TestAccountRepo) UpdateExtra(_ context.Context, _ int64, _ map[string]any) error {
	r.updateCalls++
	return nil
}

func TestGrokPermissionDeniedSafetyRefusalVariantsDoNotMutateOrFailover(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{
			name: "live_xai_sorry_cant_help",
			body: `{"code":"permission-denied","error":"I'm sorry, I can't help with that request."}`,
		},
		{
			name: "curly_apostrophe_sorry_cant_help",
			body: "{\"code\":\"permission-denied\",\"error\":\"I\u2019m sorry, I can\u2019t help with that request.\"}",
		},
		{
			name: "cannot_assist_with_request",
			body: `{"code":"permission-denied","error":"I'm sorry, I cannot assist with that request."}`,
		},
		{
			name: "cannot_fulfill_request",
			body: `{"code":"permission-denied","error":"Sorry, I can't fulfill this request."}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &grok403TestAccountRepo{}
			svc := &OpenAIGatewayService{accountRepo: repo}
			account := &Account{ID: 4901, Platform: PlatformGrok, Type: AccountTypeOAuth}
			body := []byte(tc.body)

			require.True(t, isGrokContentPolicyRejection(http.StatusForbidden, body))
			require.False(t, svc.shouldFailoverGrokUpstreamError(http.StatusForbidden, body))

			svc.handleGrokAccountUpstreamError(context.Background(), account, http.StatusForbidden, nil, body)
			require.Zero(t, repo.tempUnschedCalls)
			require.Zero(t, repo.rateLimitedCalls)
			require.Zero(t, repo.updateCalls)
			require.False(t, svc.isOpenAIAccountRuntimeBlocked(account))

			// /v1/messages pipeline must also refuse failover and avoid cooling the account.
			gin.SetMode(gin.TestMode)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			resp := &http.Response{StatusCode: http.StatusForbidden, Header: http.Header{}}
			foErr := svc.failoverOpenAIUpstreamHTTPError(context.Background(), c, account, resp, body, "", "grok-4.7")
			require.Nil(t, foErr)
			require.Zero(t, repo.tempUnschedCalls)
			require.False(t, svc.isOpenAIAccountRuntimeBlocked(account))
		})
	}
}

func TestGrokWAFChallenge403UsesShortCooldownInsteadOf30m(t *testing.T) {
	repo := &grok403TestAccountRepo{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &Account{ID: 4902, Platform: PlatformGrok, Type: AccountTypeOAuth}
	body := []byte(`<!DOCTYPE html><html><head><title>Just a moment...</title></head><body>Cloudflare Ray ID: 12345</body></html>`)
	before := time.Now()

	require.False(t, isGrokContentPolicyRejection(http.StatusForbidden, body))
	require.True(t, isGrokWAFChallengeForbidden(http.StatusForbidden, body))

	svc.handleGrokAccountUpstreamError(context.Background(), account, http.StatusForbidden, nil, body)

	require.Equal(t, 1, repo.tempUnschedCalls)
	require.Equal(t, "grok upstream waf forbidden", repo.lastTempUnschedReason)
	require.WithinDuration(t, before.Add(2*time.Minute), repo.lastTempUnschedUntil, 2*time.Second)
}

func TestGrokOpsUpstreamErrorMessageAndDetailExtractsFlatXAIError(t *testing.T) {
	cfg := &config.Config{}
	cfg.Gateway.LogUpstreamErrorBody = true
	cfg.Gateway.LogUpstreamErrorBodyMaxBytes = 2048

	body := []byte(`{"code":"permission-denied","error":"I'm sorry, I can't help with that request."}`)
	msg, detail := grokOpsUpstreamErrorMessageAndDetail(cfg, http.StatusForbidden, body, "xAI upstream returned status")
	require.Equal(t, "I'm sorry, I can't help with that request.", msg)
	require.Equal(t, string(body), detail)

	// Unstructured empty/opaque error keeps fallback prefix.
	msg2, detail2 := grokOpsUpstreamErrorMessageAndDetail(nil, http.StatusForbidden, []byte(`{}`), "xAI upstream returned status")
	require.Equal(t, "xAI upstream returned status 403", msg2)
	require.Empty(t, detail2)
}

type degradedFallbackTestRepo struct {
	AccountRepository
	allAccounts []Account
}

func (r *degradedFallbackTestRepo) GetByID(_ context.Context, id int64) (*Account, error) {
	for i := range r.allAccounts {
		if r.allAccounts[i].ID == id {
			copied := r.allAccounts[i]
			return &copied, nil
		}
	}
	return nil, errors.New("account not found")
}

func (r *degradedFallbackTestRepo) ListByGroup(_ context.Context, groupID int64) ([]Account, error) {
	var out []Account
	for i := range r.allAccounts {
		acc := r.allAccounts[i]
		if acc.Status == StatusActive && accountInGroup(&acc, groupID) {
			out = append(out, acc)
		}
	}
	return out, nil
}

func (r *degradedFallbackTestRepo) ListActiveAccountsByGroupForFallback(ctx context.Context, groupID int64) ([]Account, error) {
	return r.ListByGroup(ctx, groupID)
}

func (r *degradedFallbackTestRepo) ListSchedulableByGroupIDAndPlatform(_ context.Context, groupID int64, platform string) ([]Account, error) {
	now := time.Now()
	var out []Account
	for i := range r.allAccounts {
		acc := r.allAccounts[i]
		if acc.Platform != platform || !accountInGroup(&acc, groupID) {
			continue
		}
		if acc.Status != StatusActive || !acc.Schedulable {
			continue
		}
		if isOpenAIAccountTemporarilyUnavailable(&acc, now) {
			continue
		}
		out = append(out, acc)
	}
	return out, nil
}

type degradedFallbackConcurrencyCache struct {
	ConcurrencyCache
	loads map[int64]*AccountLoadInfo
}

func (c *degradedFallbackConcurrencyCache) AcquireAccountSlot(_ context.Context, accountID int64, maxConcurrency int, _ string) (bool, error) {
	if info := c.loads[accountID]; info != nil && info.LoadRate >= 100 {
		return false, nil
	}
	return true, nil
}

func (c *degradedFallbackConcurrencyCache) ReleaseAccountSlot(_ context.Context, _ int64, _ string) error {
	return nil
}

func (c *degradedFallbackConcurrencyCache) GetAccountsLoadBatch(_ context.Context, accounts []AccountWithConcurrency) (map[int64]*AccountLoadInfo, error) {
	out := make(map[int64]*AccountLoadInfo, len(accounts))
	for _, a := range accounts {
		if info := c.loads[a.ID]; info != nil {
			out[a.ID] = info
		} else {
			out[a.ID] = &AccountLoadInfo{AccountID: a.ID, LoadRate: 0}
		}
	}
	return out, nil
}

func (c *degradedFallbackConcurrencyCache) GetAccountsLoadBatchFresh(ctx context.Context, accounts []AccountWithConcurrency) (map[int64]*AccountLoadInfo, error) {
	return c.GetAccountsLoadBatch(ctx, accounts)
}

func newDegradedFallbackAccounts(groupID int64) (grokAcc, deepseekAcc Account) {
	grokAcc = Account{
		ID:          6,
		Name:        "Grok",
		Platform:    PlatformGrok,
		Type:        AccountTypeOAuth,
		Status:      StatusActive,
		Schedulable: true,
		Priority:    1,
		Concurrency: 5,
		GroupIDs:    []int64{groupID},
		Credentials: map[string]any{
			"model_mapping": map[string]any{"deepseek-flash": "grok-4.7"},
		},
	}
	deepseekAcc = Account{
		ID:          1,
		Name:        "DeepSeek Official",
		Platform:    PlatformDeepseek,
		Type:        AccountTypeAPIKey,
		Status:      StatusActive,
		Schedulable: true,
		Priority:    10,
		Concurrency: 25,
		GroupIDs:    []int64{groupID},
		Credentials: map[string]any{
			"model_mapping": map[string]any{"deepseek-flash": "deepseek-flash"},
		},
	}
	return grokAcc, deepseekAcc
}

func TestDegradedLowerPriorityFallbackSkipsStickyBindOnCapacityAndTempOutage(t *testing.T) {
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	defer resetOpenAIAdvancedSchedulerSettingCacheForTest()

	groupID := int64(2)
	pool := []string{PlatformDeepseek, PlatformGrok}
	baseCtx := WithCompositeCandidatePlatforms(context.Background(), pool)
	model := "deepseek-flash"

	t.Run("capacity_overflow_does_not_pin_sticky_to_fallback", func(t *testing.T) {
		grokAcc, deepseekAcc := newDegradedFallbackAccounts(groupID)
		repo := &degradedFallbackTestRepo{allAccounts: []Account{grokAcc, deepseekAcc}}
		concCache := &degradedFallbackConcurrencyCache{
			loads: map[int64]*AccountLoadInfo{
				6: {AccountID: 6, CurrentConcurrency: 5, LoadRate: 100},
				1: {AccountID: 1, CurrentConcurrency: 0, LoadRate: 0},
			},
		}
		stickyCache := &compositePoolTestCache{}
		cfg := &config.Config{}
		cfg.Gateway.Scheduling.LoadBatchEnabled = true
		svc := &OpenAIGatewayService{
			accountRepo:        repo,
			cache:              stickyCache,
			cfg:                cfg,
			concurrencyService: NewConcurrencyService(concCache),
		}

		sel, err := svc.selectAccountWithLoadAwareness(baseCtx, &groupID, PlatformComposite, "sess-cap-1", model, nil, false, "", false, OpenAIUpstreamTransportAny)
		require.NoError(t, err)
		require.EqualValues(t, 1, sel.Account.ID)
		require.True(t, sel.SkipStickyBind())
		_, hasBinding := stickyCache.binding(groupID, "openai:sess-cap-1")
		require.False(t, hasBinding, "capacity overflow to lower-priority fallback must not bind sticky session")

		// Once Grok frees capacity (and load-batch cache refreshes), next turn of the same session lands back on Grok and binds sticky.
		concCache.loads[6] = &AccountLoadInfo{AccountID: 6, CurrentConcurrency: 1, LoadRate: 20}
		svc.concurrencyService = NewConcurrencyService(concCache)
		sel2, err := svc.selectAccountWithLoadAwareness(baseCtx, &groupID, PlatformComposite, "sess-cap-1", model, nil, false, "", false, OpenAIUpstreamTransportAny)
		require.NoError(t, err)
		require.EqualValues(t, 6, sel2.Account.ID)
		require.False(t, sel2.SkipStickyBind())
		bound, hasBinding := stickyCache.binding(groupID, "openai:sess-cap-1")
		require.True(t, hasBinding)
		require.EqualValues(t, 6, bound)
	})

	t.Run("temp_unschedulable_higher_priority_does_not_pin_sticky_to_fallback", func(t *testing.T) {
		grokAcc, deepseekAcc := newDegradedFallbackAccounts(groupID)
		until := time.Now().Add(10 * time.Minute)
		grokAcc.TempUnschedulableUntil = &until
		repo := &degradedFallbackTestRepo{allAccounts: []Account{grokAcc, deepseekAcc}}
		concCache := &degradedFallbackConcurrencyCache{loads: map[int64]*AccountLoadInfo{}}
		stickyCache := &compositePoolTestCache{}
		cfg := &config.Config{}
		cfg.Gateway.Scheduling.LoadBatchEnabled = true
		svc := &OpenAIGatewayService{
			accountRepo:        repo,
			cache:              stickyCache,
			cfg:                cfg,
			concurrencyService: NewConcurrencyService(concCache),
		}

		sel, err := svc.selectAccountWithLoadAwareness(baseCtx, &groupID, PlatformComposite, "sess-outage-1", model, nil, false, "", false, OpenAIUpstreamTransportAny)
		require.NoError(t, err)
		require.EqualValues(t, 1, sel.Account.ID)
		require.True(t, sel.SkipStickyBind())
		_, hasBinding := stickyCache.binding(groupID, "openai:sess-outage-1")
		require.False(t, hasBinding, "temporary outage fallback must not pin 1h sticky session to DeepSeek")

		// When Grok recovers, next request goes straight back to Grok.
		repo.allAccounts[0].TempUnschedulableUntil = nil
		sel2, err := svc.selectAccountWithLoadAwareness(baseCtx, &groupID, PlatformComposite, "sess-outage-1", model, nil, false, "", false, OpenAIUpstreamTransportAny)
		require.NoError(t, err)
		require.EqualValues(t, 6, sel2.Account.ID)
		require.False(t, sel2.SkipStickyBind())
		bound, hasBinding := stickyCache.binding(groupID, "openai:sess-outage-1")
		require.True(t, hasBinding)
		require.EqualValues(t, 6, bound)
	})

	t.Run("transient_failover_exclusion_does_not_pin_sticky_to_fallback", func(t *testing.T) {
		grokAcc, deepseekAcc := newDegradedFallbackAccounts(groupID)
		repo := &degradedFallbackTestRepo{allAccounts: []Account{grokAcc, deepseekAcc}}
		concCache := &degradedFallbackConcurrencyCache{loads: map[int64]*AccountLoadInfo{}}
		stickyCache := &compositePoolTestCache{}
		cfg := &config.Config{}
		cfg.Gateway.Scheduling.LoadBatchEnabled = true
		svc := &OpenAIGatewayService{
			accountRepo:        repo,
			cache:              stickyCache,
			cfg:                cfg,
			concurrencyService: NewConcurrencyService(concCache),
		}

		excluded := map[int64]struct{}{6: {}}
		sel, err := svc.selectAccountWithLoadAwareness(baseCtx, &groupID, PlatformComposite, "sess-failover-1", model, excluded, false, "", false, OpenAIUpstreamTransportAny)
		require.NoError(t, err)
		require.EqualValues(t, 1, sel.Account.ID)
		require.True(t, sel.SkipStickyBind())
		_, hasBinding := stickyCache.binding(groupID, "openai:sess-failover-1")
		require.False(t, hasBinding, "transient failover to lower-priority fallback must not pin sticky session")
	})

	t.Run("explicit_platform_denial_context_length_failover_still_binds_sticky", func(t *testing.T) {
		grokAcc, deepseekAcc := newDegradedFallbackAccounts(groupID)
		repo := &degradedFallbackTestRepo{allAccounts: []Account{grokAcc, deepseekAcc}}
		concCache := &degradedFallbackConcurrencyCache{loads: map[int64]*AccountLoadInfo{}}
		stickyCache := &compositePoolTestCache{}
		cfg := &config.Config{}
		cfg.Gateway.Scheduling.LoadBatchEnabled = true
		svc := &OpenAIGatewayService{
			accountRepo:        repo,
			cache:              stickyCache,
			cfg:                cfg,
			concurrencyService: NewConcurrencyService(concCache),
		}

		deniedCtx := WithCompositePoolDeniedPlatforms(baseCtx, []string{PlatformGrok})
		sel, err := svc.selectAccountWithLoadAwareness(deniedCtx, &groupID, PlatformComposite, "sess-ctx-500k", model, nil, false, "", false, OpenAIUpstreamTransportAny)
		require.NoError(t, err)
		require.EqualValues(t, 1, sel.Account.ID)
		require.False(t, sel.SkipStickyBind())
		bound, hasBinding := stickyCache.binding(groupID, "openai:sess-ctx-500k")
		require.True(t, hasBinding, ">500k context failover must keep sticky binding to DeepSeek")
		require.EqualValues(t, 1, bound)
	})

	t.Run("permanently_disabled_higher_priority_still_binds_sticky", func(t *testing.T) {
		grokAcc, deepseekAcc := newDegradedFallbackAccounts(groupID)
		grokAcc.Schedulable = false
		repo := &degradedFallbackTestRepo{allAccounts: []Account{grokAcc, deepseekAcc}}
		concCache := &degradedFallbackConcurrencyCache{loads: map[int64]*AccountLoadInfo{}}
		stickyCache := &compositePoolTestCache{}
		cfg := &config.Config{}
		cfg.Gateway.Scheduling.LoadBatchEnabled = true
		svc := &OpenAIGatewayService{
			accountRepo:        repo,
			cache:              stickyCache,
			cfg:                cfg,
			concurrencyService: NewConcurrencyService(concCache),
		}

		sel, err := svc.selectAccountWithLoadAwareness(baseCtx, &groupID, PlatformComposite, "sess-disabled-1", model, nil, false, "", false, OpenAIUpstreamTransportAny)
		require.NoError(t, err)
		require.EqualValues(t, 1, sel.Account.ID)
		require.False(t, sel.SkipStickyBind())
		bound, hasBinding := stickyCache.binding(groupID, "openai:sess-disabled-1")
		require.True(t, hasBinding)
		require.EqualValues(t, 1, bound)
	})
}
