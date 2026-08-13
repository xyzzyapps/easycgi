package cgiserver

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Default static directory indexes (HTML only — CGI indexes are handled by resolve).
var staticIndexFiles = []string{
	"index.html",
	"index.htm",
}

// Names / prefixes never served as static files.
var staticBlockedNames = map[string]bool{
	".env": true, ".git": true, ".svn": true, ".hg": true,
	".DS_Store": true, "Thumbs.db": true,
}

// serveStatic tries to serve a static file or directory index from the
// document root. Returns true if a response was written.
//
// Uses the stdlib file server stack (ServeContent via ServeFile) for
// Range requests, MIME sniffing, and If-Modified-Since.
func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request, urlPath string) bool {
	rel := strings.TrimPrefix(urlPath, "/")
	// Root path with no CGI index: try static index.html
	target := s.DocumentRoot
	if rel != "" {
		target = filepath.Join(s.DocumentRoot, filepath.FromSlash(rel))
	}

	if isBlockedStaticPath(rel) {
		return false
	}
	real, err := s.containedPath(target)
	if err != nil {
		return false
	}
	target = real

	st, err := os.Stat(target)
	if err != nil {
		return false
	}

	if st.IsDir() {
		return s.serveStaticIndex(w, r, target)
	}

	// Never expose CGI script sources as downloadable static files.
	if s.isScriptFile(target) {
		return false
	}

	s.writeStaticHeaders(w, target)
	http.ServeFile(w, r, target)
	return true
}

func (s *Server) serveStaticIndex(w http.ResponseWriter, r *http.Request, dir string) bool {
	for _, name := range staticIndexFiles {
		idx := filepath.Join(dir, name)
		real, err := s.containedPath(idx)
		if err != nil {
			continue
		}
		st, err := os.Stat(real)
		if err != nil || st.IsDir() {
			continue
		}
		if s.isScriptFile(real) {
			continue
		}
		s.writeStaticHeaders(w, real)
		http.ServeFile(w, r, real)
		return true
	}
	return false
}

// isScriptFile reports whether absPath is a registered CGI/embed script.
func (s *Server) isScriptFile(absPath string) bool {
	absPath = filepath.Clean(absPath)
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, script := range s.Scripts {
		if filepath.Clean(script) == absPath {
			return true
		}
	}
	return false
}

func isBlockedStaticPath(rel string) bool {
	if rel == "" {
		return false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for _, p := range parts {
		if p == "" {
			continue
		}
		if staticBlockedNames[p] {
			return true
		}
		// Hidden path segments (.git, .env, .something)
		if strings.HasPrefix(p, ".") {
			return true
		}
	}
	return false
}

func (s *Server) writeStaticHeaders(w http.ResponseWriter, path string) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Light caching for fingerprinted-looking static assets; short for HTML.
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".html", ".htm":
		w.Header().Set("Cache-Control", "no-cache")
	case ".css", ".js", ".mjs", ".map",
		".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".ico",
		".woff", ".woff2", ".ttf", ".otf", ".eot",
		".mp4", ".webm", ".mp3", ".pdf", ".zip":
		if s.Debug {
			w.Header().Set("Cache-Control", "no-cache")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=86400")
		}
	default:
		if s.Debug {
			w.Header().Set("Cache-Control", "no-cache")
		}
	}
}
