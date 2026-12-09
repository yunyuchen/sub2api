package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	SessionCookieName = "spool_analytics_session"
	SessionTTL        = 7 * 24 * time.Hour
	MaxLoginAttempts  = 10
	RateLimitWindow   = 15 * time.Minute
)

// Manager handles admin password authentication, signed session cookies, Bearer tokens, and login rate limiting.
type Manager struct {
	passwordDigest [32]byte
	tokenDigest    [32]byte
	hasToken       bool
	secret         []byte
	cookieSecure   bool
	noAuth         bool

	mu       sync.Mutex
	attempts map[string][]time.Time
	nowFn    func() time.Time
}

// NewManager creates an auth Manager.
func NewManager(password, apiToken string, secret []byte, cookieSecure, noAuth bool) *Manager {
	m := &Manager{
		passwordDigest: sha256.Sum256([]byte(password)),
		secret:         append([]byte(nil), secret...),
		cookieSecure:   cookieSecure,
		noAuth:         noAuth,
		attempts:       make(map[string][]time.Time),
		nowFn:          time.Now,
	}
	if strings.TrimSpace(apiToken) != "" {
		m.tokenDigest = sha256.Sum256([]byte(apiToken))
		m.hasToken = true
	}
	return m
}

func (m *Manager) NoAuth() bool {
	return m.noAuth
}

// VerifyPassword checks password in constant time.
func (m *Manager) VerifyPassword(candidate string) bool {
	if m.noAuth {
		return true
	}
	if candidate == "" {
		return false
	}
	sum := sha256.Sum256([]byte(candidate))
	return subtle.ConstantTimeCompare(m.passwordDigest[:], sum[:]) == 1
}

// AllowLoginAttempt checks and records whether clientIP is within the failed-attempt window.
func (m *Manager) AllowLoginAttempt(clientIP string) bool {
	if m.noAuth {
		return true
	}
	now := m.nowFn()
	cutoff := now.Add(-RateLimitWindow)

	m.mu.Lock()
	defer m.mu.Unlock()

	recent := m.attempts[clientIP][:0]
	for _, ts := range m.attempts[clientIP] {
		if ts.After(cutoff) {
			recent = append(recent, ts)
		}
	}
	if len(recent) >= MaxLoginAttempts {
		m.attempts[clientIP] = recent
		return false
	}
	m.attempts[clientIP] = recent
	return true
}

// RecordFailedAttempt increments the failed login counter for clientIP.
func (m *Manager) RecordFailedAttempt(clientIP string) {
	now := m.nowFn()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.attempts[clientIP] = append(m.attempts[clientIP], now)
}

// ResetAttempts clears failed attempts for clientIP after successful login.
func (m *Manager) ResetAttempts(clientIP string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.attempts, clientIP)
}

// IssueSessionToken creates an HMAC-SHA256 signed session token.
func (m *Manager) IssueSessionToken() (string, error) {
	exp := m.nowFn().Add(SessionTTL).Unix()
	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	payload := fmt.Sprintf("%d.%s", exp, hex.EncodeToString(nonce[:]))
	sig := m.sign(payload)
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + sig, nil
}

// VerifySessionToken validates signature and expiration of a session token.
func (m *Manager) VerifySessionToken(token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return false
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	payload := string(payloadBytes)
	expectedSig := m.sign(payload)
	if subtle.ConstantTimeCompare([]byte(parts[1]), []byte(expectedSig)) != 1 {
		return false
	}
	dot := strings.IndexByte(payload, '.')
	if dot <= 0 {
		return false
	}
	exp, err := strconv.ParseInt(payload[:dot], 10, 64)
	if err != nil {
		return false
	}
	return m.nowFn().Unix() < exp
}

// SetSessionCookie writes the signed session cookie to w.
func (m *Manager) SetSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   m.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(SessionTTL.Seconds()),
	})
}

// ClearSessionCookie expires the session cookie.
func (m *Manager) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   m.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// IsAuthenticated checks either Bearer token or signed session cookie on r.
func (m *Manager) IsAuthenticated(r *http.Request) bool {
	if m.noAuth {
		return true
	}
	if m.hasToken {
		if authz := r.Header.Get("Authorization"); strings.HasPrefix(authz, "Bearer ") {
			cand := strings.TrimSpace(strings.TrimPrefix(authz, "Bearer "))
			if cand != "" {
				sum := sha256.Sum256([]byte(cand))
				if subtle.ConstantTimeCompare(m.tokenDigest[:], sum[:]) == 1 {
					return true
				}
			}
		}
	}
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || errors.Is(err, http.ErrNoCookie) {
		return false
	}
	return m.VerifySessionToken(cookie.Value)
}

func (m *Manager) sign(payload string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// ClientIP extracts the caller IP address for login rate limiting.
func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if first != "" {
			return first
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}
