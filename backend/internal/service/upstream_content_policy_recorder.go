package service

import (
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

const upstreamContentPolicyRecorderKey = "sub2api.upstream_content_policy_recorder"

// UpstreamContentPolicyRefusal carries metadata about a request-scoped content
// safety refusal returned by an upstream model provider.
type UpstreamContentPolicyRefusal struct {
	Platform          string
	AccountID         int64
	AccountName       string
	StatusCode        int
	ErrorCode         string
	Message           string
	UpstreamRequestID string
}

// UpstreamContentPolicyRecorderFunc records the triggering user prompt for an
// upstream content-policy refusal.
type UpstreamContentPolicyRecorderFunc func(UpstreamContentPolicyRefusal)

type upstreamContentPolicyRecorderHolder struct {
	once sync.Once
	fn   UpstreamContentPolicyRecorderFunc
}

// SetUpstreamContentPolicyRecorder attaches a single-shot refusal recorder to
// the current request/turn context. Calling it again on a subsequent WebSocket
// turn replaces the holder with a fresh sync.Once for that turn.
func SetUpstreamContentPolicyRecorder(c *gin.Context, fn UpstreamContentPolicyRecorderFunc) {
	if c == nil || fn == nil {
		return
	}
	c.Set(upstreamContentPolicyRecorderKey, &upstreamContentPolicyRecorderHolder{fn: fn})
}

// RecordUpstreamContentPolicyRefusal invokes the request-scoped recorder at
// most once per registration when an upstream returns a content-policy refusal.
func RecordUpstreamContentPolicyRefusal(c *gin.Context, refusal UpstreamContentPolicyRefusal) {
	if c == nil {
		return
	}
	raw, exists := c.Get(upstreamContentPolicyRecorderKey)
	if !exists {
		return
	}
	holder, ok := raw.(*upstreamContentPolicyRecorderHolder)
	if !ok || holder == nil || holder.fn == nil {
		return
	}
	holder.once.Do(func() {
		holder.fn(refusal)
	})
}

func recordGrokContentPolicyRefusal(c *gin.Context, account *Account, statusCode int, responseBody []byte, upstreamRequestID string) {
	if c == nil {
		return
	}
	refusal := UpstreamContentPolicyRefusal{
		Platform:          PlatformGrok,
		StatusCode:        statusCode,
		ErrorCode:         strings.TrimSpace(grokUpstreamErrorCode(responseBody)),
		Message:           grokContentPolicyClientMessage(responseBody),
		UpstreamRequestID: strings.TrimSpace(upstreamRequestID),
	}
	if refusal.StatusCode <= 0 {
		refusal.StatusCode = http.StatusForbidden
	}
	if account != nil {
		refusal.AccountID = account.ID
		refusal.AccountName = account.Name
		if strings.TrimSpace(account.Platform) != "" {
			refusal.Platform = account.Platform
		}
	}
	RecordUpstreamContentPolicyRefusal(c, refusal)
}
