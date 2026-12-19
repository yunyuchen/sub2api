package securityaudit

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type stubUpstreamRefusalEngine struct {
	recordedReq     Request
	recordedRefusal UpstreamRefusal
	calls           int
}

func (s *stubUpstreamRefusalEngine) EffectiveMode() Mode                    { return ModeOff }
func (s *stubUpstreamRefusalEngine) Enqueue(context.Context, Request) error { return nil }
func (s *stubUpstreamRefusalEngine) Evaluate(context.Context, Request) (*PromptDecision, error) {
	return &PromptDecision{Kind: DecisionAllow, AllowNextStage: true}, nil
}
func (s *stubUpstreamRefusalEngine) RecordUpstreamRefusal(_ context.Context, req Request, refusal UpstreamRefusal) error {
	s.calls++
	s.recordedReq = req
	s.recordedRefusal = refusal
	return nil
}

type stubBasicPromptEngine struct{}

func (stubBasicPromptEngine) EffectiveMode() Mode                    { return ModeOff }
func (stubBasicPromptEngine) Enqueue(context.Context, Request) error { return nil }
func (stubBasicPromptEngine) Evaluate(context.Context, Request) (*PromptDecision, error) {
	return &PromptDecision{Kind: DecisionAllow, AllowNextStage: true}, nil
}

func TestCoordinatorRecordUpstreamRefusal(t *testing.T) {
	engine := &stubUpstreamRefusalEngine{}
	coordinator := NewCoordinator(nil, engine)
	groupID := int64(2)

	err := coordinator.RecordUpstreamRefusal(context.Background(), Request{
		RequestID: "req-403-1",
		UserID:    88,
		Username:  "alice",
		GroupID:   &groupID,
		Provider:  "grok",
		Protocol:  "anthropic_messages",
		Model:     "deepseek-flash",
		Body:      []byte(`{"messages":[{"role":"user","content":"blocked question"}]}`),
	}, UpstreamRefusal{
		Platform:    "grok",
		AccountID:   6,
		AccountName: "Grok",
		StatusCode:  http.StatusForbidden,
		ErrorCode:   "permission-denied",
		Message:     "I'm sorry, I can't help with that request.",
	})
	require.NoError(t, err)
	require.Equal(t, 1, engine.calls)
	require.Equal(t, int64(88), engine.recordedReq.UserID)
	require.Equal(t, int64(6), engine.recordedRefusal.AccountID)

	// Engines that do not implement UpstreamRefusalRecorder are safely ignored.
	basicCoordinator := NewCoordinator(nil, stubBasicPromptEngine{})
	require.NoError(t, basicCoordinator.RecordUpstreamRefusal(context.Background(), Request{}, UpstreamRefusal{}))
	require.NoError(t, (*Coordinator)(nil).RecordUpstreamRefusal(context.Background(), Request{}, UpstreamRefusal{}))
}

func TestBuildUpstreamRefusalSnapshot(t *testing.T) {
	t.Run("extracts latest user prompt first from anthropic messages", func(t *testing.T) {
		groupID := int64(2)
		snap := buildUpstreamRefusalSnapshot(Request{
			RequestID:  "req-123",
			UserID:     88,
			Username:   "席广俊",
			UserEmail:  "user@example.com",
			APIKeyID:   9,
			APIKeyName: "dev-key",
			GroupID:    &groupID,
			GroupName:  "DeepSeek",
			Provider:   "grok",
			Endpoint:   "/v1/messages",
			Protocol:   "anthropic_messages",
			Model:      "deepseek-flash",
			Body: []byte(`{
				"system": "You are a helpful coding assistant.",
				"messages": [
					{"role": "user", "content": "earlier turn"},
					{"role": "assistant", "content": "earlier reply"},
					{"role": "user", "content": "latest triggering prompt"}
				]
			}`),
		})
		require.Equal(t, "req-123", snap.RequestID)
		require.Equal(t, "grok", snap.Provider)
		require.True(t, strings.HasPrefix(snap.FullPrompt, "latest triggering prompt"))
		require.Contains(t, snap.FullPrompt, "earlier turn")
		require.NotEmpty(t, snap.PromptHash)
		require.Equal(t, 4, snap.MessageCount)
	})

	t.Run("falls back cleanly when request body has no text", func(t *testing.T) {
		snap := buildUpstreamRefusalSnapshot(Request{
			RequestID: strings.Repeat("r", 200),
			UserID:    88,
			Provider:  "grok",
			Protocol:  "openai_images",
			Body:      []byte(`{}`),
		})
		require.Len(t, snap.RequestID, 128)
		require.Equal(t, upstreamRefusalNoTextMarker, snap.FullPrompt)
		require.Equal(t, upstreamRefusalNoTextMarker, snap.RedactedPreview)
		require.Len(t, snap.PromptHash, 64)
	})
}

func TestBuildUpstreamRefusalResultAndIssueSummary(t *testing.T) {
	result := buildUpstreamRefusalResult(UpstreamRefusal{
		Platform:          "grok",
		AccountID:         6,
		AccountName:       "Grok",
		StatusCode:        http.StatusForbidden,
		ErrorCode:         "permission-denied",
		Message:           "I'm sorry, I can't help with that request.",
		UpstreamRequestID: "xai-req-1",
	})
	require.Equal(t, EventCritical, result.Decision)
	require.Equal(t, RiskHigh, result.RiskLevel)
	require.Equal(t, ActionBlock, result.Action)
	require.Equal(t, []string{UpstreamContentPolicyCategory}, result.Categories)
	require.Equal(t, []string{UpstreamContentPolicyCategory}, result.MatchedScanners)
	require.Equal(t, UpstreamContentPolicyBackend, result.ScannerBackend)
	require.Equal(t, "grok-403:permission-denied", result.ScannerVersion)
	require.Equal(t, "grok#6 (Grok)", result.GuardEndpointID)
	require.Contains(t, result.ScannerEvidence[UpstreamContentPolicyCategory], "[grok 403]")
	require.Contains(t, result.ScannerEvidence[UpstreamContentPolicyCategory], "I'm sorry, I can't help with that request.")

	summaries := BuildIssueSummaries(*result)
	require.Len(t, summaries, 1)
	require.Equal(t, UpstreamContentPolicyCategory, summaries[0].Category)
	require.Equal(t, "上游内容策略拒答", summaries[0].Title)
	require.Equal(t, "高", summaries[0].SeverityLabel)
	require.Equal(t, "阻止", summaries[0].ActionLabel)
	require.Contains(t, summaries[0].Evidence, "[grok 403]")
}

func TestPromptServiceUpstreamRefusalSafeDefaults(t *testing.T) {
	svc := NewPromptService(nil, nil, nil, nil, nil)
	require.Equal(t, int64(1), svc.upstreamRefusalConfigVersion())
	require.NoError(t, svc.RecordUpstreamRefusal(context.Background(), Request{}, UpstreamRefusal{}))
}
