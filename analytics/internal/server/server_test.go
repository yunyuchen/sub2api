package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"spool-analytics/internal/auth"
	"spool-analytics/internal/cache"
	"spool-analytics/internal/service"
	"spool-analytics/internal/store"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	loc, _ := time.LoadLocation("Asia/Shanghai")
	nowFn := func() time.Time { return time.Date(2026, time.December, 9, 13, 15, 0, 0, loc) }
	repo := store.NewDemoRepository(loc, nowFn)
	c := cache.New(10 * time.Second)
	authMgr := auth.NewManager("test-pass", "", []byte("test-hmac-secret"), false, false)
	svc := service.NewAnalyticsService(repo, c, loc, nowFn)
	webFS := fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html><html><body>spool-analytics</body></html>")},
	}
	return New(svc, repo, authMgr, webFS)
}

func TestServerAuthAndAllPeriodsAndBreakdowns(t *testing.T) {
	srv := newTestServer(t)
	h := srv.Handler()

	// Unauthenticated request rejected
	req := httptest.NewRequest("GET", "/api/stats/meta", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Health is public
	req = httptest.NewRequest("GET", "/api/health", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on health, got %d", rec.Code)
	}

	// Login and capture cookie
	loginReq := httptest.NewRequest("POST", "/api/auth/login", bytes.NewBufferString(`{"password":"test-pass"}`))
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on login, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie")
	}
	sessionCookie := cookies[0]

	// Meta
	metaReq := httptest.NewRequest("GET", "/api/stats/meta", nil)
	metaReq.AddCookie(sessionCookie)
	metaRec := httptest.NewRecorder()
	h.ServeHTTP(metaRec, metaReq)
	if metaRec.Code != http.StatusOK {
		t.Fatalf("meta failed: %d", metaRec.Code)
	}

	// Overview across all 4 granularities
	for _, g := range []string{"week", "month", "quarter", "year"} {
		ovReq := httptest.NewRequest("GET", "/api/stats/overview?period="+g, nil)
		ovReq.AddCookie(sessionCookie)
		ovRec := httptest.NewRecorder()
		h.ServeHTTP(ovRec, ovReq)
		if ovRec.Code != http.StatusOK {
			t.Fatalf("overview %s failed: %d %s", g, ovRec.Code, ovRec.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(ovRec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("overview %s invalid json: %v", g, err)
		}
		if payload["forecast"] == nil || payload["horizons"] == nil || payload["series"] == nil {
			t.Fatalf("overview %s missing expected sections", g)
		}
	}

	// Breakdown across all 5 dimensions (including user)
	for _, dim := range []string{"model", "group", "channel", "account", "user"} {
		bdReq := httptest.NewRequest("GET", "/api/stats/breakdown?period=month&dimension="+dim, nil)
		bdReq.AddCookie(sessionCookie)
		bdRec := httptest.NewRecorder()
		h.ServeHTTP(bdRec, bdReq)
		if bdRec.Code != http.StatusOK {
			t.Fatalf("breakdown %s failed: %d %s", dim, bdRec.Code, bdRec.Body.String())
		}
	}

	// Personnel spending endpoint across granularities + search/sort
	for _, g := range []string{"week", "month", "quarter", "year"} {
		uReq := httptest.NewRequest("GET", "/api/stats/users?period="+g, nil)
		uReq.AddCookie(sessionCookie)
		uRec := httptest.NewRecorder()
		h.ServeHTTP(uRec, uReq)
		if uRec.Code != http.StatusOK {
			t.Fatalf("users %s failed: %d %s", g, uRec.Code, uRec.Body.String())
		}
		var uPayload map[string]any
		if err := json.Unmarshal(uRec.Body.Bytes(), &uPayload); err != nil {
			t.Fatalf("users %s invalid json: %v", g, err)
		}
		if uPayload["summary"] == nil || uPayload["items"] == nil {
			t.Fatalf("users %s missing summary or items", g)
		}
	}

	uFilterReq := httptest.NewRequest("GET", "/api/stats/users?period=month&search=算法组&sort_by=projected_actual_cost", nil)
	uFilterReq.AddCookie(sessionCookie)
	uFilterRec := httptest.NewRecorder()
	h.ServeHTTP(uFilterRec, uFilterReq)
	if uFilterRec.Code != http.StatusOK || !strings.Contains(uFilterRec.Body.String(), "陈宇轩") {
		t.Fatalf("expected filtered user 陈宇轩, got %d %s", uFilterRec.Code, uFilterRec.Body.String())
	}

	// CSV Export with UTF-8 BOM (model & user)
	csvReq := httptest.NewRequest("GET", "/api/stats/export.csv?period=month&dimension=model", nil)
	csvReq.AddCookie(sessionCookie)
	csvRec := httptest.NewRecorder()
	h.ServeHTTP(csvRec, csvReq)
	if csvRec.Code != http.StatusOK {
		t.Fatalf("csv export failed: %d", csvRec.Code)
	}
	bodyBytes := csvRec.Body.Bytes()
	if !bytes.HasPrefix(bodyBytes, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("expected UTF-8 BOM in CSV output")
	}
	if !strings.Contains(string(bodyBytes), "实际扣费(USD)") {
		t.Fatalf("expected Chinese CSV headers")
	}

	uCsvReq := httptest.NewRequest("GET", "/api/stats/export.csv?period=month&dimension=user", nil)
	uCsvReq.AddCookie(sessionCookie)
	uCsvRec := httptest.NewRecorder()
	h.ServeHTTP(uCsvRec, uCsvReq)
	if uCsvRec.Code != http.StatusOK {
		t.Fatalf("user csv export failed: %d", uCsvRec.Code)
	}
	uCsvBytes := uCsvRec.Body.Bytes()
	if !bytes.HasPrefix(uCsvBytes, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("expected UTF-8 BOM in user CSV output")
	}
	for _, hdr := range []string{"人员名称", "当前余额(USD)", "活跃天数", "常用模型", "预计本周期(USD)"} {
		if !strings.Contains(string(uCsvBytes), hdr) {
			t.Fatalf("user CSV missing header %q", hdr)
		}
	}

	// SPA fallback
	spaReq := httptest.NewRequest("GET", "/", nil)
	spaRec := httptest.NewRecorder()
	h.ServeHTTP(spaRec, spaReq)
	if spaRec.Code != http.StatusOK || !strings.Contains(spaRec.Body.String(), "spool-analytics") {
		t.Fatalf("unexpected SPA response: %d", spaRec.Code)
	}
}
