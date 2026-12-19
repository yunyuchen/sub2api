package service

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUpstreamContentPolicyRecorderOnceAndReRegister(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	var recorded []UpstreamContentPolicyRefusal
	SetUpstreamContentPolicyRecorder(c, func(refusal UpstreamContentPolicyRefusal) {
		recorded = append(recorded, refusal)
	})

	RecordUpstreamContentPolicyRefusal(c, UpstreamContentPolicyRefusal{Platform: PlatformGrok, StatusCode: 403, Message: "first"})
	RecordUpstreamContentPolicyRefusal(c, UpstreamContentPolicyRefusal{Platform: PlatformGrok, StatusCode: 403, Message: "duplicate"})
	require.Len(t, recorded, 1)
	require.Equal(t, "first", recorded[0].Message)

	// Re-registering (e.g. next WebSocket turn) installs a fresh sync.Once.
	SetUpstreamContentPolicyRecorder(c, func(refusal UpstreamContentPolicyRefusal) {
		recorded = append(recorded, refusal)
	})
	RecordUpstreamContentPolicyRefusal(c, UpstreamContentPolicyRefusal{Platform: PlatformGrok, StatusCode: 403, Message: "second-turn"})
	require.Len(t, recorded, 2)
	require.Equal(t, "second-turn", recorded[1].Message)
}

func TestGrok403ContentPolicyInvokesRecorderAcrossResponsePaths(t *testing.T) {
	gin.SetMode(gin.TestMode)
	account := &Account{ID: 6, Name: "Grok", Platform: PlatformGrok, Type: AccountTypeOAuth}
	svc := &OpenAIGatewayService{}

	t.Run("handleErrorResponse records grok safety refusal", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

		var got []UpstreamContentPolicyRefusal
		SetUpstreamContentPolicyRecorder(c, func(refusal UpstreamContentPolicyRefusal) {
			got = append(got, refusal)
		})

		body := `{"code":"permission-denied","error":"I'm sorry, I can't help with that request."}`
		resp := &http.Response{
			StatusCode: http.StatusForbidden,
			Header:     http.Header{"X-Request-Id": []string{"xai-123"}},
			Body:       io.NopCloser(bytes.NewBufferString(body)),
		}
		_, err := svc.handleErrorResponse(context.Background(), resp, c, account, nil, "grok-4.7")
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, w.Code)
		require.Len(t, got, 1)
		require.Equal(t, PlatformGrok, got[0].Platform)
		require.Equal(t, int64(6), got[0].AccountID)
		require.Equal(t, "Grok", got[0].AccountName)
		require.Equal(t, http.StatusForbidden, got[0].StatusCode)
		require.Equal(t, "permission-denied", got[0].ErrorCode)
		require.Equal(t, "I'm sorry, I can't help with that request.", got[0].Message)
		require.Equal(t, "xai-123", got[0].UpstreamRequestID)
	})

	t.Run("handleCompatErrorResponse records grok safety refusal", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

		var got []UpstreamContentPolicyRefusal
		SetUpstreamContentPolicyRecorder(c, func(refusal UpstreamContentPolicyRefusal) {
			got = append(got, refusal)
		})

		body := `{"code":"permission-denied","error":"I'm sorry, I can't help with that request."}`
		resp := &http.Response{
			StatusCode: http.StatusForbidden,
			Header:     http.Header{"Xai-Request-Id": []string{"xai-compat-9"}},
			Body:       io.NopCloser(bytes.NewBufferString(body)),
		}
		_, err := svc.handleCompatErrorResponse(resp, c, account, func(c *gin.Context, status int, errType, msg string) {
			c.JSON(status, gin.H{"error": gin.H{"type": errType, "message": msg}})
		}, "deepseek-flash")
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, w.Code)
		require.Len(t, got, 1)
		require.Equal(t, "xai-compat-9", got[0].UpstreamRequestID)
		require.Equal(t, "I'm sorry, I can't help with that request.", got[0].Message)
	})

	t.Run("account entitlement 403 does not invoke content policy recorder", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

		var got []UpstreamContentPolicyRefusal
		SetUpstreamContentPolicyRecorder(c, func(refusal UpstreamContentPolicyRefusal) {
			got = append(got, refusal)
		})

		body := `{"code":"account_suspended","error":"Account has been suspended"}`
		resp := &http.Response{
			StatusCode: http.StatusForbidden,
			Header:     http.Header{},
			Body:       io.NopCloser(bytes.NewBufferString(body)),
		}
		_, _ = svc.handleErrorResponse(context.Background(), resp, c, account, nil, "grok-4.7")
		require.Empty(t, got)
	})
}
