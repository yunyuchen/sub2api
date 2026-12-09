package server

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"

	"spool-analytics/internal/auth"
	"spool-analytics/internal/period"
	"spool-analytics/internal/service"
	"spool-analytics/internal/store"
)

// Server wires HTTP routes for API endpoints and the embedded Vue SPA.
type Server struct {
	svc     *service.AnalyticsService
	repo    store.Repository
	auth    *auth.Manager
	webFS   fs.FS
	mux     *http.ServeMux
	handler http.Handler
}

// New creates a configured HTTP server.
func New(svc *service.AnalyticsService, repo store.Repository, authMgr *auth.Manager, webFS fs.FS) *Server {
	s := &Server{
		svc:   svc,
		repo:  repo,
		auth:  authMgr,
		webFS: webFS,
		mux:   http.NewServeMux(),
	}
	s.registerRoutes()
	s.handler = withSecurityHeaders(s.mux)
	return s
}

func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	s.mux.HandleFunc("GET /api/auth/me", s.handleAuthMe)

	s.mux.HandleFunc("GET /api/stats/meta", s.requireAuth(s.handleMeta))
	s.mux.HandleFunc("GET /api/stats/overview", s.requireAuth(s.handleOverview))
	s.mux.HandleFunc("GET /api/stats/breakdown", s.requireAuth(s.handleBreakdown))
	s.mux.HandleFunc("GET /api/stats/users", s.requireAuth(s.handleUserSpending))
	s.mux.HandleFunc("GET /api/stats/export.csv", s.requireAuth(s.handleExportCSV))

	s.mux.HandleFunc("/", s.handleSPA)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.repo.Health(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "error",
			"error":  "database unreachable",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := auth.ClientIP(r)
	if !s.auth.AllowLoginAttempt(ip) {
		writeError(w, http.StatusTooManyRequests, "登录尝试过于频繁，请 15 分钟后再试")
		return
	}

	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式无效")
		return
	}

	if !s.auth.VerifyPassword(body.Password) {
		s.auth.RecordFailedAttempt(ip)
		writeError(w, http.StatusUnauthorized, "管理员密码错误")
		return
	}

	s.auth.ResetAttempts(ip)
	token, err := s.auth.IssueSessionToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "创建会话失败")
		return
	}
	s.auth.SetSessionCookie(w, token)
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"no_auth":       s.auth.NoAuth(),
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": s.auth.IsAuthenticated(r),
		"no_auth":       s.auth.NoAuth(),
	})
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.IsAuthenticated(r) {
			writeError(w, http.StatusUnauthorized, "请先登录管理员账号")
			return
		}
		next(w, r)
	}
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	refresh := parseBoolQuery(r, "refresh")
	res, err := s.svc.GetMeta(r.Context(), refresh)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "加载元数据失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	g, err := period.ParseGranularity(r.URL.Query().Get("period"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	key := r.URL.Query().Get("key")
	refresh := parseBoolQuery(r, "refresh")

	res, err := s.svc.GetOverview(r.Context(), g, key, refresh)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleBreakdown(w http.ResponseWriter, r *http.Request) {
	g, err := period.ParseGranularity(r.URL.Query().Get("period"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	key := r.URL.Query().Get("key")
	req := parseBreakdownQuery(r)
	refresh := parseBoolQuery(r, "refresh")

	res, win, err := s.svc.GetBreakdown(r.Context(), g, key, req, refresh)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"window":       win,
		"dimension":    res.Dimension,
		"model_source": res.ModelSource,
		"total_count":  res.TotalCount,
		"totals":       res.Totals,
		"items":        res.Items,
	})
}

func (s *Server) handleUserSpending(w http.ResponseWriter, r *http.Request) {
	g, err := period.ParseGranularity(r.URL.Query().Get("period"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	key := r.URL.Query().Get("key")
	q := r.URL.Query()
	limit := 200
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	req := store.UserSpendingQuery{
		SortBy: q.Get("sort_by"),
		Search: q.Get("search"),
		Limit:  limit,
	}
	refresh := parseBoolQuery(r, "refresh")

	res, win, err := s.svc.GetUserSpending(r.Context(), g, key, req, refresh)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"window":      win,
		"summary":     res.Summary,
		"total_count": res.TotalCount,
		"items":       res.Items,
	})
}

func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	g, err := period.ParseGranularity(r.URL.Query().Get("period"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	key := r.URL.Query().Get("key")
	req := parseBreakdownQuery(r)

	data, filename, err := s.svc.ExportBreakdownCSV(r.Context(), g, key, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "API endpoint not found")
		return
	}
	if s.webFS == nil {
		http.Error(w, "frontend assets not embedded", http.StatusNotFound)
		return
	}

	reqPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if reqPath == "" || reqPath == "." {
		reqPath = "index.html"
	}

	if info, err := fs.Stat(s.webFS, reqPath); err == nil && !info.IsDir() {
		if strings.HasPrefix(reqPath, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else if reqPath == "index.html" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.FileServer(http.FS(s.webFS)).ServeHTTP(w, r)
		return
	}

	// SPA fallback to index.html
	indexBytes, err := fs.ReadFile(s.webFS, "index.html")
	if err != nil {
		http.Error(w, "frontend build missing (run web build first)", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(indexBytes)
}

func parseBreakdownQuery(r *http.Request) store.BreakdownQuery {
	q := r.URL.Query()
	dim := store.BreakdownDimension(strings.ToLower(strings.TrimSpace(q.Get("dimension"))))
	if dim == "" {
		dim = store.DimModel
	}
	limit := 50
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	return store.BreakdownQuery{
		Dimension:   dim,
		ModelSource: q.Get("model_source"),
		SortBy:      q.Get("sort_by"),
		Search:      q.Get("search"),
		Limit:       limit,
	}
}

func parseBoolQuery(r *http.Request, name string) bool {
	v := strings.TrimSpace(r.URL.Query().Get(name))
	return v == "1" || strings.EqualFold(v, "true")
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
