package cgiserver

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaticFileServe(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "assets/app.css", "body{color:red}")
	writeFile(t, dir, "assets/logo.png", "\x89PNG\r\n") // not a real PNG; content still served
	writeFile(t, dir, "readme.txt", "hello static")

	s := testServer(t, dir, map[string]string{".py": "python3"})

	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/readme.txt", nil))
	if rr.Code != 200 || rr.Body.String() != "hello static" {
		t.Fatalf("txt: code=%d body=%q", rr.Code, rr.Body.String())
	}

	rr = httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/assets/app.css", nil))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "color:red") {
		t.Fatalf("css: code=%d body=%q", rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "css") && ct != "" {
		// ServeFile sets based on extension; allow empty on some OS edge cases
		t.Logf("css content-type=%q", ct)
	}
}

func TestStaticDirectoryIndexHTML(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "site/index.html", "<h1>static site</h1>")
	writeFile(t, dir, "site/page.html", "<p>page</p>")

	s := testServer(t, dir, map[string]string{})

	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/site", nil))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "static site") {
		t.Fatalf("dir index: code=%d body=%q", rr.Code, rr.Body.String())
	}

	rr = httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/site/page.html", nil))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "page") {
		t.Fatalf("page: code=%d body=%q", rr.Code, rr.Body.String())
	}
}

func TestStaticRootIndexHTMLWhenNoCGI(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "index.html", "<h1>welcome</h1>")
	s := testServer(t, dir, map[string]string{}) // no scripts

	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/", nil))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "welcome") {
		t.Fatalf("root index: code=%d body=%q", rr.Code, rr.Body.String())
	}
}

func TestCGIBeatsStaticSameName(t *testing.T) {
	// If both hello.py (script route /hello) and hello.html exist, /hello is CGI.
	// /hello.html is static.
	dir := t.TempDir()
	py := findPython(t)
	writeFile(t, dir, "hello.py", "print('Content-Type: text/plain')\nprint()\nprint('from-cgi')\n")
	writeFile(t, dir, "hello.html", "<p>from-static</p>")

	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{".py": py}
	_ = s.resolveDocumentRoot()
	_ = s.indexScripts()

	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/hello", nil))
	if !strings.Contains(rr.Body.String(), "from-cgi") {
		t.Fatalf("expected CGI: %q", rr.Body.String())
	}

	rr = httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/hello.html", nil))
	if !strings.Contains(rr.Body.String(), "from-static") {
		t.Fatalf("expected static: %q", rr.Body.String())
	}
}

func TestStaticDoesNotExposeScriptSource(t *testing.T) {
	dir := t.TempDir()
	py := findPython(t)
	writeFile(t, dir, "secret.py", "print('Content-Type: text/plain')\nprint()\nprint('ok')\n")

	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{".py": py}
	_ = s.resolveDocumentRoot()
	_ = s.indexScripts()

	// Raw source path must not be downloadable
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/secret.py", nil))
	if rr.Code == 200 && strings.Contains(rr.Body.String(), "print(") {
		t.Fatalf("script source exposed: code=%d body=%q", rr.Code, rr.Body.String())
	}
	// Route without extension still runs as CGI
	rr = httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/secret", nil))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "ok") {
		t.Fatalf("cgi route: code=%d body=%q", rr.Code, rr.Body.String())
	}
}

func TestStaticBlocksDotfiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ".env", "SECRET=1")
	writeFile(t, dir, ".git/config", "x")
	if err := os.MkdirAll(filepath.Join(dir, "ok"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "ok/visible.txt", "yes")

	s := testServer(t, dir, map[string]string{})

	for _, path := range []string{"/.env", "/.git/config"} {
		rr := httptest.NewRecorder()
		s.ServeHTTP(rr, httptest.NewRequest("GET", path, nil))
		if rr.Code == 200 {
			t.Errorf("%s should not be served, got 200 body=%q", path, rr.Body.String())
		}
	}

	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/ok/visible.txt", nil))
	if rr.Code != 200 || rr.Body.String() != "yes" {
		t.Fatalf("visible: code=%d body=%q", rr.Code, rr.Body.String())
	}
}

func TestStaticPathTraversal(t *testing.T) {
	dir := t.TempDir()
	// file outside root
	outside := filepath.Join(filepath.Dir(dir), "outside-secret.txt")
	_ = os.WriteFile(outside, []byte("nope"), 0o644)
	t.Cleanup(func() { _ = os.Remove(outside) })

	writeFile(t, dir, "in.txt", "in")
	s := testServer(t, dir, map[string]string{})

	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/../outside-secret.txt", nil))
	if rr.Code == 200 && strings.Contains(rr.Body.String(), "nope") {
		t.Fatal("path traversal succeeded")
	}
}

func TestStaticNoDirectoryListing(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "only/a.txt", "a")
	// no index.html in only/
	s := testServer(t, dir, map[string]string{})

	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/only", nil))
	if rr.Code != 404 {
		t.Fatalf("expected 404 without index, got %d body=%q", rr.Code, rr.Body.String())
	}
}
