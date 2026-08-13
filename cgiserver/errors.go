package cgiserver

import (
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Optional custom error pages in the document root (first match wins):
//
// Production:
//
//	404.html  500.html
//	errors/404.html  errors/500.html
//	_errors/404.html
//
// Debug (preferred when -debug is on, then fall back to production names):
//
//	500.debug.html  errors/500.debug.html
var errorPageDirs = []string{"", "errors", "_errors"}

// serveError writes a status response.
//
//   - debug mode: show full detail (exception text, etc.)
//   - production: hide detail from the client (still safe generic page)
//
// Custom pages from the document root override the built-in template when present.
func (s *Server) serveError(w http.ResponseWriter, r *http.Request, code int, detail string) {
	publicDetail := ""
	if s.Debug {
		publicDetail = detail
	}

	if s.tryCustomErrorPage(w, r, code) {
		return
	}
	writeBuiltinError(w, r, code, publicDetail, s.Debug)
}

func (s *Server) tryCustomErrorPage(w http.ResponseWriter, r *http.Request, code int) bool {
	if s.DocumentRoot == "" {
		return false
	}
	base := strconv.Itoa(code)
	// In debug, prefer 500.debug.html over 500.html
	var names []string
	if s.Debug {
		names = []string{base + ".debug.html", base + ".html"}
	} else {
		names = []string{base + ".html"}
	}

	for _, name := range names {
		for _, dir := range errorPageDirs {
			var path string
			if dir == "" {
				path = filepath.Join(s.DocumentRoot, name)
			} else {
				path = filepath.Join(s.DocumentRoot, dir, name)
			}
			if !isSafePath(s.DocumentRoot, path) {
				continue
			}
			st, err := os.Stat(path)
			if err != nil || st.IsDir() {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "no-cache")
			w.WriteHeader(code)
			_, _ = w.Write(data)
			return true
		}
	}
	return false
}

func writeBuiltinError(w http.ResponseWriter, r *http.Request, code int, detail string, debug bool) {
	title := http.StatusText(code)
	if title == "" {
		title = "Error"
	}

	// Prefer JSON when the client asks for it (APIs / curl -H Accept: application/json).
	accept := r.Header.Get("Accept")
	if strings.Contains(accept, "application/json") && !strings.Contains(accept, "text/html") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(code)
		if debug && detail != "" {
			fmt.Fprintf(w, `{"error":%s,"status":%d,"path":%s,"detail":%s,"debug":true}`+"\n",
				jsonString(title), code, jsonString(r.URL.Path), jsonString(detail))
		} else {
			fmt.Fprintf(w, `{"error":%s,"status":%d,"path":%s}`+"\n",
				jsonString(title), code, jsonString(r.URL.Path))
		}
		return
	}

	path := html.EscapeString(r.URL.Path)
	escTitle := html.EscapeString(title)
	blurb := defaultBlurb(code)

	var detailBlock string
	if debug && detail != "" {
		detailBlock = fmt.Sprintf(
			`<div class="detail-wrap"><p class="detail-label">Debug detail</p><pre class="detail">%s</pre></div>`,
			html.EscapeString(detail))
	}

	modeBadge := ""
	modeFoot := "easycgi"
	if debug {
		modeBadge = `<span class="badge">debug</span>`
		modeFoot = "easycgi · debug mode — error details are visible"
	}

	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%d %s</title>
<style>
  :root { color-scheme: light dark; }
  * { box-sizing: border-box; }
  body {
    margin: 0; min-height: 100vh;
    font-family: ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
    display: grid; place-items: center;
    background: #0f1115; color: #e8eaed;
  }
  @media (prefers-color-scheme: light) {
    body { background: #f4f5f7; color: #1a1d23; }
    .card { background: #fff; border-color: #e2e5eb; box-shadow: 0 8px 30px rgba(0,0,0,.06); }
    .code { color: #5b6abf; }
    .muted, .foot { color: #6b7280; }
    a { color: #3b4cca; }
    .detail-wrap { background: #f8f9fb; border-color: #e2e5eb; }
    .badge { background: #fef3c7; color: #92400e; }
  }
  .card {
    width: min(32rem, calc(100%% - 2rem));
    padding: 2rem 1.75rem;
    border-radius: 14px;
    background: #171a21;
    border: 1px solid #2a2f3a;
    box-shadow: 0 12px 40px rgba(0,0,0,.35);
  }
  .top { display: flex; align-items: center; gap: .75rem; margin-bottom: .25rem; }
  .code {
    font-size: 3rem; font-weight: 700; letter-spacing: -0.04em;
    line-height: 1; margin: 0;
    color: #8b9cf7;
  }
  .badge {
    font-size: .7rem; font-weight: 600; text-transform: uppercase;
    letter-spacing: .06em; padding: .2rem .5rem; border-radius: 999px;
    background: #3d3419; color: #fbbf24;
  }
  h1 { font-size: 1.25rem; font-weight: 600; margin: .5rem 0 .75rem; }
  p { margin: 0 0 .5rem; line-height: 1.5; }
  .muted { color: #9aa3b2; font-size: .95rem; }
  .detail-wrap {
    margin-top: 1rem; padding: .75rem .85rem;
    border-radius: 8px;
    background: rgba(255,255,255,.04);
    border: 1px solid rgba(255,255,255,.06);
  }
  .detail-label {
    margin: 0 0 .4rem; font-size: .7rem; font-weight: 600;
    text-transform: uppercase; letter-spacing: .05em; color: #fbbf24;
  }
  .detail {
    margin: 0; padding: 0; font-size: .85rem; line-height: 1.45;
    white-space: pre-wrap; word-break: break-word;
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  }
  .path { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: .9rem; }
  .actions { margin-top: 1.25rem; display: flex; gap: .75rem; flex-wrap: wrap; }
  a {
    color: #a8b6ff; text-decoration: none; font-size: .9rem;
  }
  a:hover { text-decoration: underline; }
  .foot {
    margin-top: 1.5rem; font-size: .75rem; color: #6b7280;
  }
</style>
</head>
<body>
  <main class="card">
    <div class="top">
      <p class="code">%d</p>
      %s
    </div>
    <h1>%s</h1>
    <p class="muted">%s</p>
    <p class="muted path">%s %s</p>
    %s
    <div class="actions">
      <a href="/">← Home</a>
    </div>
    <p class="foot">%s</p>
  </main>
</body>
</html>
`, code, escTitle, code, modeBadge, escTitle, html.EscapeString(blurb),
		html.EscapeString(r.Method), path, detailBlock, modeFoot)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	if debug {
		w.Header().Set("X-Easycgi-Mode", "debug")
	} else {
		w.Header().Set("X-Easycgi-Mode", "production")
	}
	w.WriteHeader(code)
	_, _ = w.Write([]byte(body))
}

func defaultBlurb(code int) string {
	switch code {
	case http.StatusBadRequest:
		return "The request could not be understood."
	case http.StatusUnauthorized:
		return "Authentication is required."
	case http.StatusForbidden:
		return "You do not have permission to access this resource."
	case http.StatusNotFound:
		return "No script or file matches this path."
	case http.StatusMethodNotAllowed:
		return "This HTTP method is not allowed here."
	case http.StatusRequestEntityTooLarge:
		return "The request body is too large."
	case http.StatusUnsupportedMediaType:
		return "Unsupported content type."
	case http.StatusInternalServerError:
		return "The script failed while handling the request."
	case http.StatusBadGateway:
		return "The upstream script or interpreter returned an invalid response."
	case http.StatusServiceUnavailable:
		return "The service is temporarily unavailable."
	case http.StatusGatewayTimeout:
		return "The script took too long to respond."
	default:
		return "Something went wrong while handling the request."
	}
}

func jsonString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\', '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
