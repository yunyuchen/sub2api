package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/securityaudit"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type upstreamRefusalCapturePromptEngine struct {
	requests []securityaudit.Request
	refusals []securityaudit.UpstreamRefusal
}

func (e *upstreamRefusalCapturePromptEngine) EffectiveMode() securityaudit.Mode {
	return securityaudit.ModeOff
}
func (e *upstreamRefusalCapturePromptEngine) Enqueue(context.Context, securityaudit.Request) error {
	return nil
}
func (e *upstreamRefusalCapturePromptEngine) Evaluate(context.Context, securityaudit.Request) (*securityaudit.PromptDecision, error) {
	return &securityaudit.PromptDecision{Kind: securityaudit.DecisionAllow, AllowNextStage: true}, nil
}
func (e *upstreamRefusalCapturePromptEngine) RecordUpstreamRefusal(_ context.Context, req securityaudit.Request, refusal securityaudit.UpstreamRefusal) error {
	e.requests = append(e.requests, req.Clone())
	e.refusals = append(e.refusals, refusal)
	return nil
}

func TestRunSecurityAuditRegistersUpstreamRefusalRecorderEvenWhenGuardOff(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

	groupID := int64(2)
	apiKey := &service.APIKey{
		ID:      12,
		Name:    "test-key",
		GroupID: &groupID,
		Group:   &service.Group{ID: 2, Name: "DeepSeek", Platform: service.PlatformComposite},
		User:    &service.User{ID: 88, Username: "席广俊", Email: "user88@example.com"},
	}
	subject := middleware2.AuthSubject{UserID: 88}
	engine := &upstreamRefusalCapturePromptEngine{}
	coordinator := securityaudit.NewCoordinator(nil, engine)

	body := []byte(`{"model":"deepseek-flash","messages":[{"role":"user","content":"sensitive question"}]}`)
	decision := runSecurityAudit(c, nil, coordinator, nil, apiKey, subject, service.ContentModerationProtocolAnthropicMessages, "deepseek-flash", body, "http")
	require.NotNil(t, decision)
	require.True(t, decision.AllowNextStage)

	// Second delegated runSecurityAudit call (e.g. Composite -> OpenAIGatewayHandler)
	// hits cacheCompletion and preserves the original inbound recorder.
	second := runSecurityAudit(c, nil, coordinator, nil, apiKey, subject, service.ContentModerationProtocolOpenAIResponses, "grok-4.7", []byte(`{"input":"translated"}`), "http")
	require.Nil(t, second)

	// Simulate X-Request-Id header written by response middleware before refusal.
	c.Writer.Header().Set("X-Request-Id", "req-composite-403")

	service.RecordUpstreamContentPolicyRefusal(c, service.UpstreamContentPolicyRefusal{
		Platform:          service.PlatformGrok,
		AccountID:         6,
		AccountName:       "Grok",
		StatusCode:        http.StatusForbidden,
		ErrorCode:         "permission-denied",
		Message:           "I'm sorry, I can't help with that request.",
		UpstreamRequestID: "xai-req-77",
	})
	// Duplicate call on the same request is ignored by sync.Once.
	service.RecordUpstreamContentPolicyRefusal(c, service.UpstreamContentPolicyRefusal{
		Platform:   service.PlatformGrok,
		AccountID:  6,
		StatusCode: http.StatusForbidden,
		Message:    "duplicate",
	})

	require.Len(t, engine.requests, 1)
	require.Len(t, engine.refusals, 1)
	require.Equal(t, "req-composite-403", engine.requests[0].RequestID)
	require.Equal(t, int64(88), engine.requests[0].UserID)
	require.Equal(t, "席广俊", engine.requests[0].Username)
	require.Equal(t, "user88@example.com", engine.requests[0].UserEmail)
	require.Equal(t, "DeepSeek", engine.requests[0].GroupName)
	require.Equal(t, service.PlatformGrok, engine.requests[0].Provider)
	require.Equal(t, int64(6), engine.requests[0].AccountID)
	require.Equal(t, "deepseek-flash", engine.requests[0].Model)
	require.Equal(t, service.ContentModerationProtocolAnthropicMessages, engine.requests[0].Protocol)
	require.Equal(t, body, engine.requests[0].Body)
	require.Equal(t, "I'm sorry, I can't help with that request.", engine.refusals[0].Message)
}
