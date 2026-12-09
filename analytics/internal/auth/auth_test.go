package auth

import (
	"net/http/httptest"
	"testing"
)

func TestAuthCookieTokenAndRateLimit(t *testing.T) {
	mgr := NewManager("s3cr3t-pass", "api-tok-123", []byte("hmac-secret-key"), false, false)

	if !mgr.VerifyPassword("s3cr3t-pass") {
		t.Fatal("expected valid password")
	}
	if mgr.VerifyPassword("wrong-pass") {
		t.Fatal("expected wrong password rejection")
	}

	tok, err := mgr.IssueSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if !mgr.VerifySessionToken(tok) {
		t.Fatal("expected issued session token to verify")
	}
	if mgr.VerifySessionToken(tok + "tampered") {
		t.Fatal("expected tampered token rejection")
	}

	// Bearer token test
	req := httptest.NewRequest("GET", "/api/stats/meta", nil)
	req.Header.Set("Authorization", "Bearer api-tok-123")
	if !mgr.IsAuthenticated(req) {
		t.Fatal("expected valid bearer token auth")
	}

	// Rate limit test
	ip := "10.0.0.5"
	for i := 0; i < MaxLoginAttempts; i++ {
		if !mgr.AllowLoginAttempt(ip) {
			t.Fatalf("attempt %d should be allowed", i)
		}
		mgr.RecordFailedAttempt(ip)
	}
	if mgr.AllowLoginAttempt(ip) {
		t.Fatal("expected rate limit after MaxLoginAttempts")
	}
	mgr.ResetAttempts(ip)
	if !mgr.AllowLoginAttempt(ip) {
		t.Fatal("expected attempts cleared after ResetAttempts")
	}
}
