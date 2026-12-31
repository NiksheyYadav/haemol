// Package web holds the HTTP routes. Every route is registered once, through public()
// or authed(). A test checks that every non-public route rejects anonymous calls and never
// shows one account's data to another.
package web

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/biomarkly/biomarkly/internal/auth"
	"github.com/biomarkly/biomarkly/internal/docintel"
	"github.com/biomarkly/biomarkly/internal/know"
	"github.com/biomarkly/biomarkly/internal/store"
)

//go:embed static
var staticFS embed.FS

const cookieName = "bm_session"

func init() {
	// Windows can report .mjs as text/plain, which browsers refuse for modules.
	_ = mime.AddExtensionType(".mjs", "text/javascript")
	_ = mime.AddExtensionType(".js", "text/javascript")
	_ = mime.AddExtensionType(".json", "application/json")
	_ = mime.AddExtensionType(".woff2", "font/woff2")
}

// Server is the whole web app.
type Server struct {
	cfg      Config
	st       *store.Store
	di       *docintel.Client
	log      *slog.Logger
	signupIP *auth.Limiter
	loginIP  *auth.Limiter
	api      *auth.Limiter
	mux      *http.ServeMux
	Routes   []Route
	bg       context.Context
}

// Route is one registered endpoint.
type Route struct {
	Pattern string
	Public  bool
}

type authedFn func(w http.ResponseWriter, r *http.Request, owner string)

// New builds the server and registers every route.
func New(bg context.Context, cfg Config, st *store.Store, log *slog.Logger) *Server {
	s := &Server{cfg: cfg, st: st, log: log, bg: bg,
		di:       &docintel.Client{Endpoint: cfg.DocIntelEndpoint, Key: cfg.DocIntelKey},
		signupIP: auth.NewLimiter(time.Hour, cfg.SignupsPerIPHour), loginIP: auth.NewLimiter(15*time.Minute, 20), api: auth.NewLimiter(time.Minute, 240),
		mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) public(pattern string, h http.HandlerFunc) {
	s.Routes = append(s.Routes, Route{pattern, true})
	s.mux.HandleFunc(pattern, h)
}

func (s *Server) authed(pattern string, h authedFn) {
	s.Routes = append(s.Routes, Route{pattern, false})
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		owner, ok := s.owner(w, r)
		if !ok {
			return
		}
		h(w, r, owner)
	})
}

func (s *Server) routes() {
	s.public("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	s.public("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := s.st.Ping(ctx); err != nil {
			http.Error(w, "database not ready", 503)
			return
		}
		w.Write([]byte("ready"))
	})
	s.public("POST /api/signup", s.signup)
	s.public("POST /api/login", s.login)
	s.public("GET /api/config", s.publicConfig)
	s.public("GET /api/tests", s.testGuide)

	s.authed("POST /api/logout", s.logout)
	s.authed("GET /api/me", s.me)
	s.authed("DELETE /api/me", s.deleteMe)
	s.authed("GET /api/reports", s.listReports)
	s.authed("POST /api/reports", s.upload)
	s.authed("GET /api/reports/{id}", s.getReport)
	s.authed("DELETE /api/reports/{id}", s.deleteReport)
	s.authed("GET /api/reports/{id}/file", s.reportFile)
	s.authed("POST /api/reports/{id}/keep", s.keepReport)
	s.authed("POST /api/reports/{id}/retry", s.retryReport)
	s.authed("POST /api/reports/{id}/observations", s.addObservation)
	s.authed("PATCH /api/reports/{id}/observations/{oid}", s.editObservation)
	s.authed("DELETE /api/reports/{id}/observations/{oid}", s.removeObservation)
	s.authed("POST /api/reports/{id}/confirm", s.confirm)
	s.authed("GET /api/reports/{id}/results", s.results)
	s.authed("GET /api/reports/{id}/export.csv", s.exportCSV)
	s.authed("GET /api/reports/{id}/export.fhir.json", s.exportFHIR)

	sub, _ := fs.Sub(staticFS, "static")
	fileSrv := http.FileServer(http.FS(sub))
	s.public("GET /", func(w http.ResponseWriter, r *http.Request) { fileSrv.ServeHTTP(w, r) })
}

// Handler returns the full handler with security headers and request logging.
func (s *Server) Handler() http.Handler { return s.wrap(s.mux) }

func (s *Server) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob: data:; style-src 'self' 'unsafe-inline'; script-src 'self'; worker-src 'self' blob:; connect-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: 200}
		next.ServeHTTP(sw, r)
		// the log carries no health values, no ids and no query strings
		if r.URL.Path != "/healthz" {
			s.log.Info("req", "m", r.Method, "route", routeLabel(r), "code", sw.code, "ms", time.Since(start).Milliseconds())
		}
	})
}

func routeLabel(r *http.Request) string {
	if r.Pattern != "" {
		return r.Pattern
	}
	return "unmatched"
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(c int) { w.code = c; w.ResponseWriter.WriteHeader(c) }

// ---------- helpers

func (s *Server) clientIP(r *http.Request) string {
	// Behind the Azure ingress the LAST entry is the address the proxy saw. Earlier entries
	// can be written by the caller, so they are never trusted for rate limits.
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		parts := strings.Split(xf, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) secureCookie() bool { return strings.HasPrefix(s.cfg.PublicURL, "https://") }

// owner finds the signed-in account. For anything that changes data it also requires the
// custom header X-Biomarkly, which a browser will not add on a cross-site request (CSRF defence).
func (s *Server) owner(w http.ResponseWriter, r *http.Request) (string, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		fail(w, 401, "please sign in")
		return "", false
	}
	if r.Method != "GET" && r.Method != "HEAD" && r.Header.Get("X-Biomarkly") != "1" {
		fail(w, 403, "missing header")
		return "", false
	}
	id, err := s.st.SessionUser(r.Context(), c.Value)
	if err != nil {
		fail(w, 401, "please sign in")
		return "", false
	}
	if !s.api.Allow(id) {
		fail(w, 429, "too many requests, slow down")
		return "", false
	}
	return id, true
}

// notFound writes the right error and returns true when err is not nil.
// A row that belongs to someone else looks exactly like a missing row.
func (s *Server) notFound(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, store.ErrNotFound) {
		fail(w, 404, "not found")
		return true
	}
	s.log.Error("store error", "err", err.Error())
	fail(w, 500, "something went wrong")
	return true
}

func readJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}

// ---------- accounts

// testGuide returns the whole test guide. It holds no user data.
func (s *Server) testGuide(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=3600")
	writeJSON(w, 200, know.All())
}

func (s *Server) publicConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"signups_open": !s.cfg.SignupsDisabled, "uploads_open": !s.cfg.ReadOnly, "ocr": s.di.Configured(),
		"retention_days": s.cfg.RetentionDays, "max_file_mb": s.cfg.MaxFileMB, "max_pages": s.cfg.MaxPagesPerReport, "uploads_per_day": s.cfg.MaxUploadsPerDay})
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, userID string) error {
	tok, err := s.st.CreateSession(r.Context(), userID, s.cfg.sessionTTL())
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true, Secure: s.secureCookie(), SameSite: http.SameSiteLaxMode, MaxAge: s.cfg.SessionDays * 86400})
	return nil
}

type creds struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Agree    bool   `json:"agree"`
}

func (s *Server) signup(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Biomarkly") != "1" {
		fail(w, 403, "missing header")
		return
	}
	if s.cfg.SignupsDisabled {
		fail(w, 503, "New sign-ups are paused for now. Please try again later.")
		return
	}
	if !s.signupIP.Allow(s.clientIP(r)) {
		fail(w, 429, "Too many sign-ups from your network. Please try later.")
		return
	}
	var c creds
	if readJSON(r, &c) != nil {
		fail(w, 400, "bad request")
		return
	}
	if !c.Agree {
		fail(w, 400, "Please agree to the privacy notice and terms.")
		return
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(c.Email))
	if err != nil || len(addr.Address) > 200 || addr.Address != strings.TrimSpace(c.Email) {
		fail(w, 400, "Please enter a valid email address.")
		return
	}
	if err := auth.ValidPassword(c.Password); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if n, err := s.st.CountUsersToday(r.Context()); err == nil && n >= s.cfg.GlobalSignupsDay {
		fail(w, 503, "Sign-ups are full for today. Please try tomorrow.")
		return
	}
	email := strings.ToLower(addr.Address)
	if _, err := s.st.UserByEmail(r.Context(), email); err == nil {
		fail(w, 409, "That email already has an account. Please sign in.")
		return
	}
	id, err := s.st.CreateUser(r.Context(), email, auth.Hash(c.Password))
	if err != nil {
		fail(w, 409, "That email already has an account. Please sign in.")
		return
	}
	if err := s.startSession(w, r, id); err != nil {
		fail(w, 500, "something went wrong")
		return
	}
	writeJSON(w, 201, map[string]string{"email": email})
}

const dummyHash = "argon2id$19456$2$1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Biomarkly") != "1" {
		fail(w, 403, "missing header")
		return
	}
	if !s.loginIP.Allow(s.clientIP(r)) {
		fail(w, 429, "Too many tries. Please wait a few minutes.")
		return
	}
	var c creds
	if readJSON(r, &c) != nil {
		fail(w, 400, "bad request")
		return
	}
	u, err := s.st.UserByEmail(r.Context(), strings.ToLower(strings.TrimSpace(c.Email)))
	ok := err == nil && auth.Verify(c.Password, u.PWHash)
	if err != nil {
		auth.Verify(c.Password, dummyHash) // same time whether or not the email exists
	}
	if !ok {
		fail(w, 401, "Email or password is not right.")
		return
	}
	if err := s.startSession(w, r, u.ID); err != nil {
		fail(w, 500, "something went wrong")
		return
	}
	writeJSON(w, 200, map[string]string{"email": u.Email})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, owner string) {
	if c, err := r.Cookie(cookieName); err == nil {
		_ = s.st.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.secureCookie()})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, owner string) {
	n, _ := s.st.CountReportsToday(r.Context(), owner)
	writeJSON(w, 200, map[string]any{"uploads_today": n, "uploads_per_day": s.cfg.MaxUploadsPerDay})
}

func (s *Server) deleteMe(w http.ResponseWriter, r *http.Request, owner string) {
	if err := s.st.DeleteAccount(r.Context(), owner); s.notFound(w, err) {
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.secureCookie()})
	writeJSON(w, 200, map[string]bool{"deleted": true})
}

// PurgeLoop deletes expired reports once an hour.
func (s *Server) PurgeLoop(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		_ = s.st.FailStuck(ctx, 10*time.Minute)
		n, err := s.st.PurgeExpired(ctx, time.Duration(s.cfg.RetentionDays)*24*time.Hour)
		if err != nil {
			s.log.Error("purge", "err", err.Error())
		} else if n > 0 {
			s.log.Info("purged expired reports", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
