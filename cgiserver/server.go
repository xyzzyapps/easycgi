// Package cgiserver implements a zero-config multi-language CGI server.
//
// Adapted from ideas in github.com/mback2k/simple-cgi-server (GPLv3).
package cgiserver

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mback2k/simple-cgi-server/accesslog"
)

// Defaults.
const (
	DefaultAddr         = ":8080"
	DefaultTimeout      = 30 * time.Second
	DefaultMaxBodyBytes = 10 << 20 // 10 MiB
)

// index basenames tried when the URL points at a directory (or bare "/").
var indexNames = []string{"index", "Index"}

// Server is a zero-config CGI + static HTTP server.
type Server struct {
	Address      string
	DocumentRoot string

	// Debug: verbose errors, auto-reindex each request, /_easycgi/* routes.
	Debug bool

	// Timeout for each CGI/embed process (0 = no limit). Default 30s.
	Timeout time.Duration

	// MaxBodyBytes caps request bodies (0 = unlimited). Default 10 MiB.
	MaxBodyBytes int64

	// TrustProxy uses X-Forwarded-For / X-Forwarded-Proto when set.
	TrustProxy bool

	// AccessLog writes combined-ish request lines to stderr (default true).
	AccessLog bool

	// SQLitePath enables request logging to SQLite (empty = disabled).
	// Typical value: "easycgi.db"
	SQLitePath string

	// Quiet suppresses per-language "skipping" notes at startup.
	Quiet bool

	// SecurityHeaders adds baseline response headers (nosniff, frame deny, etc.).
	// Default true. CORS is off unless CORSOrigin is set.
	SecurityHeaders bool

	// CORSOrigin if non-empty enables CORS for that origin (or "*" ).
	CORSOrigin string

	mu           sync.RWMutex
	Interpreters map[string]string // ext → interpreter path ("" = exec file)
	Scripts      map[string]string // route stem → absolute script path
	InheritEnv   []string

	// realDocRoot is DocumentRoot after EvalSymlinks (for containment checks).
	realDocRoot string

	accessStore *accesslog.Store
}

// New creates a server with production-safe defaults.
func New() *Server {
	return &Server{
		Address:         DefaultAddr,
		DocumentRoot:    ".",
		Debug:           false,
		Timeout:         DefaultTimeout,
		MaxBodyBytes:    DefaultMaxBodyBytes,
		TrustProxy:      false,
		AccessLog:       true,
		SecurityHeaders: true,
		Interpreters:    map[string]string{},
		Scripts:         map[string]string{},
		InheritEnv: []string{
			"PATH", "HOME", "LANG", "TMPDIR", "TEMP", "TMP",
			"SystemRoot", "USERPROFILE", "COMSPEC", "PATHEXT",
		},
	}
}

// Prepare resolves the document root, discovers interpreters, and indexes scripts.
func (s *Server) Prepare() error {
	if err := s.resolveDocumentRoot(); err != nil {
		return err
	}
	if err := s.discoverInterpreters(); err != nil {
		return err
	}
	if err := s.indexScripts(); err != nil {
		return err
	}
	s.SQLitePath = NormalizeSQLitePath(s.SQLitePath)
	if s.SQLitePath != "" && s.accessStore == nil {
		store, err := accesslog.Open(s.SQLitePath)
		if err != nil {
			return fmt.Errorf("sqlite log: %w", err)
		}
		s.accessStore = store
		if !s.Quiet {
			fmt.Fprintf(os.Stderr, "easycgi: sqlite log → %s\n", store.Path())
		}
	}
	return nil
}

// NormalizeSQLitePath maps empty / off / accidental flag values to disabled.
func NormalizeSQLitePath(p string) string {
	p = strings.TrimSpace(p)
	switch strings.ToLower(p) {
	case "", "off", "none", "false", "0", "-":
		return ""
	}
	// PowerShell sometimes drops "" and the next flag becomes the path.
	if strings.HasPrefix(p, "-") {
		return ""
	}
	return p
}

// Close flushes SQLite logs and releases resources.
func (s *Server) Close() error {
	if s.accessStore != nil {
		return s.accessStore.Close()
	}
	return nil
}

// AccessStore returns the SQLite access log store (may be nil).
func (s *Server) AccessStore() *accesslog.Store { return s.accessStore }

// Handler returns the server as an http.Handler (for custom http.Server / shutdown).
func (s *Server) Handler() http.Handler { return s }

// ListenAndServe starts a blocking HTTP server (no graceful shutdown).
// Prefer http.Server + Shutdown from main for production.
func (s *Server) ListenAndServe() error {
	if len(s.Scripts) == 0 && len(s.Interpreters) == 0 {
		if err := s.Prepare(); err != nil {
			return err
		}
	}
	s.LogStartup()
	return http.ListenAndServe(s.Address, s)
}

// LogStartup prints listen address, mode, and routes to stderr.
func (s *Server) LogStartup() {
	mode := "production"
	if s.Debug {
		mode = "debug (auto-reindex each request)"
	}
	fmt.Fprintf(os.Stderr, "easycgi: serving %s on http://localhost%s (%s)\n", s.DocumentRoot, s.Address, mode)
	fmt.Fprintf(os.Stderr, "easycgi: timeout=%s max-body=%d trust-proxy=%v access-log=%v\n",
		s.Timeout, s.MaxBodyBytes, s.TrustProxy, s.AccessLog)
	if s.accessStore != nil {
		fmt.Fprintf(os.Stderr, "easycgi: sqlite → %s (use easycgi-dashboard -db %s)\n",
			s.accessStore.Path(), s.accessStore.Path())
	}
	s.logRoutes()
}

func (s *Server) resolveDocumentRoot() error {
	root, err := filepath.Abs(s.DocumentRoot)
	if err != nil {
		return err
	}
	st, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("document root is not a directory: %s", root)
	}
	s.DocumentRoot = root
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		// fall back to abs path if EvalSymlinks fails (rare on Windows junctions)
		real = root
	}
	s.realDocRoot = real
	return nil
}

func (s *Server) logRoutes() {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.Scripts) == 0 {
		fmt.Fprintf(os.Stderr, "easycgi: warning: no scripts found under %s\n", s.DocumentRoot)
		return
	}
	stems := make([]string, 0, len(s.Scripts))
	for stem := range s.Scripts {
		stems = append(stems, stem)
	}
	sort.Strings(stems)
	fmt.Fprintf(os.Stderr, "easycgi: %d script route(s):\n", len(stems))
	for _, stem := range stems {
		rel, _ := filepath.Rel(s.DocumentRoot, s.Scripts[stem])
		fmt.Fprintf(os.Stderr, "  /%s  →  %s\n", stem, filepath.ToSlash(rel))
	}
}

// Routes returns a copy of the script route map.
func (s *Server) Routes() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]string, len(s.Scripts))
	for k, v := range s.Scripts {
		out[k] = v
	}
	return out
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	rw := &statusWriter{ResponseWriter: w, status: 200}
	s.applySecurityHeaders(rw, r)

	// Body size limit
	if s.MaxBodyBytes > 0 && r.Body != nil {
		r.Body = http.MaxBytesReader(rw, r.Body, s.MaxBodyBytes)
	}

	if s.TrustProxy {
		applyTrustedProxy(r)
	}

	// CORS preflight
	if r.Method == http.MethodOptions && s.CORSOrigin != "" {
		rw.WriteHeader(http.StatusNoContent)
		s.logAccess(r, rw, time.Since(start), 0, "cors")
		return
	}

	urlPath := cleanURLPath(r.URL.Path)
	kind := "miss"
	var scriptDur time.Duration

	// Debug control plane
	if s.Debug && strings.HasPrefix(urlPath, "/_easycgi") {
		s.serveDebug(rw, r, urlPath)
		kind = "debug"
		s.logAccess(r, rw, time.Since(start), 0, kind)
		return
	}

	// Debug: reindex scripts every request so new files appear immediately.
	if s.Debug {
		s.reindexDebug()
	}

	// 1) CGI / embed / binary / shell
	if match, ok := s.resolve(urlPath); ok {
		kind = "cgi:" + match.Stem
		t0 := time.Now()
		if err := s.runCGI(rw, r, match); err != nil {
			fmt.Fprintf(os.Stderr, "easycgi: cgi error: %v\n", err)
			s.serveError(rw, r, http.StatusInternalServerError, err.Error())
		}
		scriptDur = time.Since(t0)
		s.logAccess(r, rw, time.Since(start), scriptDur, kind)
		return
	}

	// 2) Static files
	if s.serveStatic(rw, r, urlPath) {
		kind = "static"
		s.logAccess(r, rw, time.Since(start), 0, kind)
		return
	}

	// 3) 404
	s.serveError(rw, r, http.StatusNotFound, "")
	s.logAccess(r, rw, time.Since(start), 0, kind)
}

func (s *Server) reindexDebug() {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.Scripts
	if err := s.indexScriptsLocked(); err != nil {
		// Keep previous map on conflict / error so the server stays up.
		s.Scripts = prev
		fmt.Fprintf(os.Stderr, "easycgi: reindex failed (keeping previous routes): %v\n", err)
	}
}

func (s *Server) logAccess(r *http.Request, rw *statusWriter, total, script time.Duration, kind string) {
	status := rw.status
	bytes := rw.bytes
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}

	totalMs := float64(total.Microseconds()) / 1000.0
	scriptMs := float64(script.Microseconds()) / 1000.0

	if s.AccessLog {
		if scriptMs > 0 {
			fmt.Fprintf(os.Stderr, "%s %s %s %d %s script=%s %s\n",
				host, r.Method, r.URL.RequestURI(), status,
				total.Round(time.Microsecond), script.Round(time.Microsecond), kind)
		} else {
			fmt.Fprintf(os.Stderr, "%s %s %s %d %s %s\n",
				host, r.Method, r.URL.RequestURI(), status, total.Round(time.Microsecond), kind)
		}
	}

	if s.accessStore != nil {
		s.accessStore.Log(accesslog.Event{
			TS:         time.Now().UTC(),
			Method:     r.Method,
			Path:       r.URL.Path,
			Query:      r.URL.RawQuery,
			Status:     status,
			DurationMs: totalMs,
			ScriptMs:   scriptMs,
			Bytes:      bytes,
			ClientIP:   host,
			UserAgent:  r.UserAgent(),
			Kind:       kind,
			Host:       r.Host,
			Referer:    r.Referer(),
		})
	}
}

func (s *Server) applySecurityHeaders(w http.ResponseWriter, r *http.Request) {
	if s.SecurityHeaders {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer-when-downgrade")
		w.Header().Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		// Conservative default; apps that need embedding can disable SecurityHeaders.
		if w.Header().Get("Content-Security-Policy") == "" {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'")
		}
	}
	if s.CORSOrigin != "" {
		w.Header().Set("Access-Control-Allow-Origin", s.CORSOrigin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS, HEAD")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept")
		w.Header().Set("Access-Control-Max-Age", "86400")
		if s.CORSOrigin != "*" {
			w.Header().Add("Vary", "Origin")
		}
	}
}

// statusWriter captures status code and response size for access logs.
type statusWriter struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

func cleanURLPath(p string) string {
	if p == "" {
		p = "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return path.Clean(p)
}

// isSafePath ensures target is inside root (no path traversal).
func isSafePath(root, target string) bool {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	return pathInside(absRoot, absTarget)
}

// pathInside reports whether target is root or a descendant (after clean).
func pathInside(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// containedPath resolves symlinks and ensures the real path stays under realDocRoot.
// Returns cleaned absolute path or error if outside the allowlisted document root.
func (s *Server) containedPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	// Resolve intermediate symlinks when possible
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		// File may not exist yet; still enforce lexical containment
		if !isSafePath(s.DocumentRoot, abs) {
			return "", fmt.Errorf("path escapes document root: %s", abs)
		}
		return abs, nil
	}
	root := s.realDocRoot
	if root == "" {
		root = s.DocumentRoot
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err == nil {
		root = realRoot
	}
	if !pathInside(root, real) {
		return "", fmt.Errorf("symlink escapes document root: %s → %s", abs, real)
	}
	return real, nil
}
