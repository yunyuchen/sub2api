package securityaudit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	UpstreamContentPolicyCategory = "upstream_content_policy"
	UpstreamContentPolicyBackend  = "upstream_content_policy"
	UpstreamContentPolicyPolicyID = "upstream_content_policy"

	upstreamRefusalRecordTimeout = 5 * time.Second
	upstreamRefusalNoTextMarker  = "[无文本内容]"
)

// UpstreamRefusal describes a request-scoped content safety refusal returned by
// an upstream provider (for example, xAI Grok HTTP 403 safety refusals).
type UpstreamRefusal struct {
	Platform          string
	AccountID         int64
	AccountName       string
	StatusCode        int
	ErrorCode         string
	Message           string
	UpstreamRequestID string
}

// UpstreamRefusalRecorder is an optional capability implemented by PromptService
// to persist triggering prompts when an upstream provider refuses a request for
// content safety without requiring external Qwen3Guard scanning.
type UpstreamRefusalRecorder interface {
	RecordUpstreamRefusal(ctx context.Context, req Request, refusal UpstreamRefusal) error
}

// RecordUpstreamRefusal forwards an upstream content-policy refusal to the
// underlying prompt audit service when supported.
func (c *Coordinator) RecordUpstreamRefusal(ctx context.Context, req Request, refusal UpstreamRefusal) error {
	if c == nil || c.prompt == nil {
		return nil
	}
	recorder, ok := c.prompt.(UpstreamRefusalRecorder)
	if !ok {
		return nil
	}
	return recorder.RecordUpstreamRefusal(ctx, req, refusal)
}

// RecordUpstreamRefusal asynchronously persists the triggering prompt and
// upstream refusal evidence into prompt_audit_events. It does not require
// Qwen3Guard scanning to be enabled and never blocks the gateway HTTP response.
func (s *PromptService) RecordUpstreamRefusal(_ context.Context, req Request, refusal UpstreamRefusal) error {
	if s == nil || s.repo == nil {
		return nil
	}
	select {
	case s.enqueueSlots <- struct{}{}:
	default:
		if s.metrics != nil {
			s.metrics.IncDropped()
		}
		LogWarn(EventEnqueueDropped, mergeLogFields(requestLogFields(req), map[string]any{
			"status":     "dropped",
			"error_code": "upstream_refusal_queue_busy",
		}))
		return nil
	}

	s.lifecycleMu.Lock()
	parentCtx := s.background
	s.lifecycleMu.Unlock()
	if parentCtx == nil {
		parentCtx = context.Background()
	}

	reqCopy := req.Clone()
	s.enqueueWG.Add(1)
	go func() {
		defer s.enqueueWG.Done()
		defer func() { <-s.enqueueSlots }()
		ctx, cancel := context.WithTimeout(parentCtx, upstreamRefusalRecordTimeout)
		defer cancel()
		_ = s.recordUpstreamRefusalSync(ctx, reqCopy, refusal)
	}()
	return nil
}

func (s *PromptService) recordUpstreamRefusalSync(ctx context.Context, req Request, refusal UpstreamRefusal) error {
	if s == nil || s.repo == nil {
		return nil
	}
	if platform := strings.TrimSpace(refusal.Platform); platform != "" {
		req.Provider = platform
	}
	if refusal.AccountID > 0 {
		req.AccountID = refusal.AccountID
	}

	snapshot := buildUpstreamRefusalSnapshot(req)
	result := buildUpstreamRefusalResult(refusal)
	configVersion := s.upstreamRefusalConfigVersion()

	event, err := s.repo.RecordBlocking(ctx, snapshot.Redacted(), configVersion, result, true)
	if err != nil {
		LogWarn(EventResultRecordFailed, mergeLogFields(snapshotLogFields(snapshot), map[string]any{
			"status":            "failed",
			"error_code":        "upstream_refusal_record_failed",
			"http_status":       refusal.StatusCode,
			"guard_endpoint_id": result.GuardEndpointID,
		}))
		return err
	}
	fields := mergeLogFields(snapshotLogFields(snapshot), map[string]any{
		"status":            "recorded",
		"decision":          string(result.Decision),
		"risk_level":        string(result.RiskLevel),
		"action":            string(result.Action),
		"http_status":       refusal.StatusCode,
		"guard_endpoint_id": result.GuardEndpointID,
	})
	if event != nil {
		fields["event_id"] = event.ID
	}
	LogInfo(EventFindingRecorded, fields)
	return nil
}

func (s *PromptService) upstreamRefusalConfigVersion() int64 {
	if s != nil && s.config != nil {
		if cfg, ok := s.config.Active(); ok && cfg.ConfigVersion >= 1 {
			return cfg.ConfigVersion
		}
	}
	return 1
}

func buildUpstreamRefusalSnapshot(req Request) PromptSnapshot {
	snapshot, err := ExtractPromptSnapshot(req)
	if err != nil {
		fallbackText := upstreamRefusalNoTextMarker
		digestInput := req.Body
		if len(digestInput) == 0 {
			digestInput = []byte(fallbackText)
		}
		digest := sha256.Sum256(digestInput)
		stage := strings.TrimSpace(req.Stage)
		if stage == "" {
			stage = "http"
		}
		snapshot = PromptSnapshot{
			RequestID:          req.RequestID,
			UserID:             req.UserID,
			UsernameSnapshot:   req.Username,
			UserEmailSnapshot:  req.UserEmail,
			APIKeyID:           req.APIKeyID,
			APIKeyNameSnapshot: req.APIKeyName,
			GroupID:            cloneInt64Ptr(req.GroupID),
			GroupName:          req.GroupName,
			Provider:           req.Provider,
			Endpoint:           req.Endpoint,
			Protocol:           req.Protocol,
			Model:              req.Model,
			PromptHash:         hex.EncodeToString(digest[:]),
			RedactedPreview:    fallbackText,
			FullPrompt:         fallbackText,
			PromptLength:       0,
			MessageCount:       0,
			Stage:              stage,
		}
	}
	return clampSnapshotColumnLengths(snapshot)
}

func clampSnapshotColumnLengths(snapshot PromptSnapshot) PromptSnapshot {
	snapshot.RequestID = capColumnRunes(strings.TrimSpace(snapshot.RequestID), 128)
	snapshot.UsernameSnapshot = capColumnRunes(strings.TrimSpace(snapshot.UsernameSnapshot), 255)
	snapshot.UserEmailSnapshot = capColumnRunes(strings.TrimSpace(snapshot.UserEmailSnapshot), 320)
	snapshot.APIKeyNameSnapshot = capColumnRunes(strings.TrimSpace(snapshot.APIKeyNameSnapshot), 255)
	snapshot.GroupName = capColumnRunes(strings.TrimSpace(snapshot.GroupName), 255)
	snapshot.Provider = capColumnRunes(strings.TrimSpace(snapshot.Provider), 64)
	snapshot.Endpoint = capColumnRunes(strings.TrimSpace(snapshot.Endpoint), 128)
	snapshot.Protocol = capColumnRunes(strings.TrimSpace(snapshot.Protocol), 64)
	snapshot.Model = capColumnRunes(strings.TrimSpace(snapshot.Model), 255)
	return snapshot
}

func capColumnRunes(value string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(value) <= maxRunes {
		return value
	}
	runes := []rune(value)
	return string(runes[:maxRunes])
}

func buildUpstreamRefusalResult(refusal UpstreamRefusal) *NormalizedResult {
	platform := strings.ToLower(strings.TrimSpace(refusal.Platform))
	if platform == "" {
		platform = "upstream"
	}
	version := platform
	if refusal.StatusCode > 0 {
		version = fmt.Sprintf("%s-%d", platform, refusal.StatusCode)
	}
	if code := strings.TrimSpace(refusal.ErrorCode); code != "" {
		version = fmt.Sprintf("%s:%s", version, code)
	}

	guardEndpoint := platform
	if refusal.AccountID > 0 {
		if name := strings.TrimSpace(refusal.AccountName); name != "" {
			guardEndpoint = fmt.Sprintf("%s#%d (%s)", platform, refusal.AccountID, name)
		} else {
			guardEndpoint = fmt.Sprintf("%s#%d", platform, refusal.AccountID)
		}
	}

	evidenceParts := make([]string, 0, 3)
	if refusal.StatusCode > 0 {
		evidenceParts = append(evidenceParts, fmt.Sprintf("[%s %d]", platform, refusal.StatusCode))
	} else {
		evidenceParts = append(evidenceParts, fmt.Sprintf("[%s]", platform))
	}
	if msg := strings.TrimSpace(refusal.Message); msg != "" {
		evidenceParts = append(evidenceParts, msg)
	} else {
		evidenceParts = append(evidenceParts, "Request blocked by upstream content policy")
	}
	if reqID := strings.TrimSpace(refusal.UpstreamRequestID); reqID != "" {
		evidenceParts = append(evidenceParts, fmt.Sprintf("(upstream_req=%s)", reqID))
	}
	evidence := RedactPreview(strings.Join(evidenceParts, " "), 160)

	return &NormalizedResult{
		Decision:        EventCritical,
		RiskLevel:       RiskHigh,
		Action:          ActionBlock,
		Safety:          "Unsafe",
		Categories:      []string{UpstreamContentPolicyCategory},
		MatchedScanners: []string{UpstreamContentPolicyCategory},
		ScannerScores:   map[string]float64{UpstreamContentPolicyCategory: 1},
		ScannerEvidence: map[string]string{UpstreamContentPolicyCategory: evidence},
		ScannerBackend:  UpstreamContentPolicyBackend,
		ScannerVersion:  capColumnRunes(version, 128),
		GuardEndpointID: capColumnRunes(guardEndpoint, 128),
		PolicyID:        UpstreamContentPolicyPolicyID,
		PolicyVersion:   1,
		ChunkTotal:      0,
		LatencyMS:       0,
	}
}
