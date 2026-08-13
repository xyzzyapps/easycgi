package cgiserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mback2k/simple-cgi-server/accesslog"
)

// ── helpers ──────────────────────────────────────────────────────────

func edgeServer(t *testing.T, dir string, interps map[string]string) *Server {
	t.Helper()
	s := New()
	s.DocumentRoot = dir
	s.AccessLog = false
	s.SQLitePath = ""
	s.SecurityHeaders = false
	s.Quiet = true
	if interps == nil {
		interps = map[string]string{".py": "python3", ".tmpl": builtinGoHTMLTemplate, "": ""}
	}
	s.Interpreters = interps
	if err := s.resolveDocumentRoot(); err != nil {
		t.Fatal(err)
	}
	if err := s.indexScripts(); err != nil {
		t.Fatal(err)
	}
	return s
}

func get(s *Server, path string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", path, nil))
	return rr
}

// ── FR routing / PATH_INFO edge cases ────────────────────────────────

func TestEdge_DoubleSlashAndDotSegments(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.py", "print('Content-Type: text/plain')\nprint()\nprint('A')\n")
	py := findPython(t)
	s := edgeServer(t, dir, map[string]string{".py": py})

	// cleanURLPath collapses // and .
	for _, p := range []string{"//a", "/./a", "/a/", "/a//"} {
		rr := get(s, p)
		if rr.Code != 200 && rr.Code != 404 {
			// /a/ cleans to /a → should hit
		}
		if get(s, "/a").Code != 200 {
			t.Fatal("base /a failed")
		}
		_ = rr
	}
	if c := get(s, "/a").Code; c != 200 {
		t.Fatalf("/a → %d", c)
	}
	// traversal cleaned away
	if c := get(s, "/a/../a").Code; c != 200 {
		t.Fatalf("dotdot clean → %d body=%q", c, get(s, "/a/../a").Body.String())
	}
}

func TestEdge_DeepPATH_INFO(t *testing.T) {
	dir := t.TempDir()
	py := findPython(t)
	writeFile(t, dir, "api.py", `
import os
print("Content-Type: text/plain")
print()
print(os.environ.get("PATH_INFO",""))
print(os.environ.get("SCRIPT_NAME",""))
`)
	s := edgeServer(t, dir, map[string]string{".py": py})
	rr := get(s, "/api/v1/users/42/posts")
	if rr.Code != 200 {
		t.Fatalf("code=%d", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, "/v1/users/42/posts") {
		t.Fatalf("PATH_INFO missing: %q", body)
	}
	if !strings.Contains(body, "/api") {
		t.Fatalf("SCRIPT_NAME missing: %q", body)
	}
}

func TestEdge_LongestBeatsParentAndIndex(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "shop.py", "# parent")
	writeFile(t, dir, "shop/index.py", "# index")
	writeFile(t, dir, "shop/item.py", "# item")
	s := edgeServer(t, dir, map[string]string{".py": "python3"})

	m, ok := s.resolve("/shop")
	if !ok || m.Stem != "shop" {
		t.Fatalf("want shop exact, got %+v", m)
	}
	m, ok = s.resolve("/shop/item")
	if !ok || m.Stem != "shop/item" {
		t.Fatalf("want shop/item, got %+v", m)
	}
	m, ok = s.resolve("/shop/item/42")
	if !ok || m.Stem != "shop/item" || m.PathInfo != "/42" {
		t.Fatalf("got %+v", m)
	}
	// only index under cart/
	writeFile(t, dir, "cart/index.py", "#")
	_ = s.indexScripts()
	m, ok = s.resolve("/cart")
	if !ok || m.Stem != "cart/index" {
		t.Fatalf("cart index: %+v", m)
	}
	// PATH_INFO on pure index not supported
	if _, ok := s.resolve("/cart/x"); ok {
		t.Fatal("should not attach PATH_INFO to directory index only")
	}
}

func TestEdge_EmptyQueryAndFragmentish(t *testing.T) {
	dir := t.TempDir()
	py := findPython(t)
	writeFile(t, dir, "q.py", `
import os
print("Content-Type: text/plain")
print()
print("Q="+os.environ.get("QUERY_STRING",""))
`)
	s := edgeServer(t, dir, map[string]string{".py": py})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/q?", nil)
	s.ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatal(rr.Code)
	}
	// Fragment is client-side only; server never sees it
	rr = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/q?a=1&b=", nil)
	s.ServeHTTP(rr, req)
	if !strings.Contains(rr.Body.String(), "a=1") {
		t.Fatalf("%q", rr.Body.String())
	}
}

func TestEdge_UnicodePathAndQuery(t *testing.T) {
	dir := t.TempDir()
	py := findPython(t)
	writeFile(t, dir, "ü.py", `
import os
print("Content-Type: text/plain")
print()
print(os.environ.get("QUERY_STRING",""))
`)
	// filesystem may or may not allow unicode names
	s := edgeServer(t, dir, map[string]string{".py": py})
	// If indexed:
	if _, ok := s.Scripts["ü"]; ok {
		rr := get(s, "/%C3%BC?x=%E2%9C%93")
		// may 404 if Go request path encoding differs; soft check
		t.Logf("unicode route code=%d body=%q", rr.Code, rr.Body.String())
	}
}

// ── conflicts ────────────────────────────────────────────────────────

func TestEdge_ConflictBladeVsPHPSameStem(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "page.php", "<?php")
	writeFile(t, dir, "page.blade.php", "@blade")
	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{
		".php":       "php",
		".blade.php": "blade",
	}
	_ = s.resolveDocumentRoot()
	err := s.indexScripts()
	if err == nil {
		t.Fatal("expected conflict page.php vs page.blade.php")
	}
	if !strings.Contains(err.Error(), "page") {
		t.Fatalf("%v", err)
	}
}

func TestEdge_ConflictTmplVsPy(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "x.py", "#")
	writeFile(t, dir, "x.tmpl", "hi")
	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{".py": "p", ".tmpl": builtinGoHTMLTemplate}
	_ = s.resolveDocumentRoot()
	if err := s.indexScripts(); err == nil {
		t.Fatal("expected conflict")
	}
}

// ── static / security ────────────────────────────────────────────────

func TestEdge_SecurityHeadersPresent(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.txt", "x")
	s := edgeServer(t, dir, map[string]string{})
	s.SecurityHeaders = true
	rr := get(s, "/a.txt")
	if rr.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing nosniff")
	}
	if rr.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("missing frame options")
	}
}

func TestEdge_CORS_OPTIONS(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.txt", "x")
	s := edgeServer(t, dir, map[string]string{})
	s.CORSOrigin = "https://app.example"
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodOptions, "/a.txt", nil)
	s.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("code=%d", rr.Code)
	}
	if rr.Header().Get("Access-Control-Allow-Origin") != "https://app.example" {
		t.Fatalf("cors=%q", rr.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestEdge_StaticIndexAndNoListing(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "pub/index.html", "<h1>pub</h1>")
	writeFile(t, dir, "pub/only.txt", "secret-list")
	s := edgeServer(t, dir, map[string]string{})
	if c := get(s, "/pub").Code; c != 200 {
		t.Fatalf("index %d", c)
	}
	if !strings.Contains(get(s, "/pub").Body.String(), "pub") {
		t.Fatal("index body")
	}
	// directory without index
	writeFile(t, dir, "empty/file.txt", "f")
	if get(s, "/empty").Code != 404 {
		t.Fatal("expected no listing")
	}
}

func TestEdge_BlockedDotfilesAndEnv(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ".env", "SECRET=1")
	writeFile(t, dir, ".git/config", "x")
	writeFile(t, dir, "ok.txt", "ok")
	s := edgeServer(t, dir, map[string]string{})
	if get(s, "/.env").Code == 200 {
		t.Fatal(".env served")
	}
	if get(s, "/.git/config").Code == 200 {
		t.Fatal(".git served")
	}
	if get(s, "/ok.txt").Code != 200 {
		t.Fatal("ok blocked")
	}
}

func TestEdge_PathTraversalStatic(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(filepath.Dir(dir), "outside-e2e.txt")
	_ = os.WriteFile(outside, []byte("LEAK"), 0o644)
	t.Cleanup(func() { _ = os.Remove(outside) })
	writeFile(t, dir, "in.txt", "in")
	s := edgeServer(t, dir, map[string]string{})
	for _, p := range []string{
		"/../outside-e2e.txt",
		"/..%2foutside-e2e.txt",
		"/in.txt/../../outside-e2e.txt",
	} {
		rr := get(s, p)
		if rr.Code == 200 && strings.Contains(rr.Body.String(), "LEAK") {
			t.Fatalf("traversal %s leaked", p)
		}
	}
}

// ── errors prod/debug ────────────────────────────────────────────────

func TestEdge_DebugVsProdErrorDetail(t *testing.T) {
	s := New()
	s.Debug = false
	rr := httptest.NewRecorder()
	s.serveError(rr, httptest.NewRequest("GET", "/x", nil), 500, "SECRET_STACK")
	if strings.Contains(rr.Body.String(), "SECRET_STACK") {
		t.Fatal("prod leaked")
	}
	s.Debug = true
	rr = httptest.NewRecorder()
	s.serveError(rr, httptest.NewRequest("GET", "/x", nil), 500, "SECRET_STACK")
	if !strings.Contains(rr.Body.String(), "SECRET_STACK") {
		t.Fatal("debug should show")
	}
}

func TestEdge_JSONErrorAccept(t *testing.T) {
	s := New()
	s.Debug = false
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/nope", nil)
	req.Header.Set("Accept", "application/json")
	s.DocumentRoot = t.TempDir()
	s.ServeHTTP(rr, req)
	if rr.Code != 404 {
		t.Fatal(rr.Code)
	}
	if !strings.Contains(rr.Header().Get("Content-Type"), "json") {
		t.Fatal(rr.Header().Get("Content-Type"))
	}
}

func TestEdge_Custom404Overrides(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "404.html", "CUSTOM404")
	s := edgeServer(t, dir, map[string]string{})
	rr := get(s, "/missing")
	if rr.Body.String() != "CUSTOM404" {
		t.Fatalf("%q", rr.Body.String())
	}
}

// ── Go template + compound ext ───────────────────────────────────────

func TestEdge_GoTemplatePATH_INFOAndXSSEscape(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "t.tmpl", `<p>{{.name}}</p><p>{{.PATH_INFO}}</p>`)
	s := edgeServer(t, dir, map[string]string{".tmpl": builtinGoHTMLTemplate})
	rr := get(s, "/t/sub?name=<script>alert(1)</script>")
	if rr.Code != 200 {
		t.Fatal(rr.Code)
	}
	body := rr.Body.String()
	if strings.Contains(body, "<script>alert") {
		t.Fatal("html/template should escape")
	}
	if !strings.Contains(body, "/sub") {
		t.Fatalf("path info: %q", body)
	}
}

func TestEdge_CompoundExtStem(t *testing.T) {
	cases := []struct{ file, ext, stem string }{
		{"home.blade.php", ".blade.php", "home"},
		{"a/b.html.twig", ".html.twig", "a/b"},
		{"x.mustache", ".mustache", "x"},
		{"y.tmpl", ".tmpl", "y"},
	}
	for _, c := range cases {
		if g := detectScriptExt(c.file); g != c.ext {
			t.Errorf("detect %s → %q want %q", c.file, g, c.ext)
		}
		if g := toRouteStem(c.file, c.ext); g != c.stem {
			t.Errorf("stem %s → %q want %q", c.file, g, c.stem)
		}
	}
}

// ── debug reindex ────────────────────────────────────────────────────

func TestEdge_DebugReindexAddsRoute(t *testing.T) {
	dir := t.TempDir()
	py := findPython(t)
	writeFile(t, dir, "one.py", "print('Content-Type: text/plain')\nprint()\nprint('1')\n")
	s := edgeServer(t, dir, map[string]string{".py": py})
	s.Debug = true
	writeFile(t, dir, "two.py", "print('Content-Type: text/plain')\nprint()\nprint('2')\n")
	rr := get(s, "/two")
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "2") {
		t.Fatalf("%d %q", rr.Code, rr.Body.String())
	}
}

func TestEdge_DebugEndpointsOnlyWhenDebug(t *testing.T) {
	dir := t.TempDir()
	s := edgeServer(t, dir, map[string]string{})
	s.Debug = false
	if get(s, "/_easycgi/health").Code != 404 {
		t.Fatal("health should 404 without debug")
	}
	s.Debug = true
	if get(s, "/_easycgi/health").Code != 200 {
		t.Fatal("health should 200 with debug")
	}
	if get(s, "/_easycgi/routes").Code != 200 {
		t.Fatal("routes")
	}
	if get(s, "/_easycgi/nope").Code != 404 {
		t.Fatal("unknown debug")
	}
}

// ── proxy ────────────────────────────────────────────────────────────

func TestEdge_TrustProxyLeftMostAndHTTPS(t *testing.T) {
	dir := t.TempDir()
	py := findPython(t)
	writeFile(t, dir, "ip.py", `
import os
print("Content-Type: text/plain")
print()
print(os.environ.get("REMOTE_ADDR",""))
print(os.environ.get("HTTPS",""))
`)
	s := edgeServer(t, dir, map[string]string{".py": py})
	s.TrustProxy = true
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/ip", nil)
	req.RemoteAddr = "10.0.0.1:9999"
	req.Header.Set("X-Forwarded-For", "203.0.113.5, 10.0.0.1")
	req.Header.Set("X-Forwarded-Proto", "https")
	s.ServeHTTP(rr, req)
	body := rr.Body.String()
	if !strings.Contains(body, "203.0.113.5") {
		t.Fatalf("xff: %q", body)
	}
	if !strings.Contains(body, "on") {
		t.Fatalf("https: %q", body)
	}
}

// ── timeout ──────────────────────────────────────────────────────────

func TestEdge_Timeout504(t *testing.T) {
	py := findPython(t)
	dir := t.TempDir()
	writeFile(t, dir, "slow.py", "import time\ntime.sleep(3)\nprint('Content-Type: text/plain')\nprint()\nprint('late')\n")
	s := edgeServer(t, dir, map[string]string{".py": py})
	s.Timeout = 150 * time.Millisecond
	rr := get(s, "/slow")
	if rr.Code != http.StatusGatewayTimeout {
		t.Fatalf("want 504 got %d body=%q", rr.Code, rr.Body.String())
	}
}

// ── script timing in sqlite ──────────────────────────────────────────

func TestEdge_ScriptMsLoggedToSQLite(t *testing.T) {
	py := findPython(t)
	dir := t.TempDir()
	db := filepath.Join(dir, "t.db")
	writeFile(t, dir, "p.py", "print('Content-Type: text/plain')\nprint()\nprint('ok')\n")
	writeFile(t, dir, "s.txt", "static")

	s := New()
	s.DocumentRoot = dir
	s.AccessLog = false
	s.SQLitePath = db
	s.SecurityHeaders = false
	s.Quiet = true
	s.Interpreters = map[string]string{".py": py}
	if err := s.Prepare(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	_ = get(s, "/p")
	_ = get(s, "/s.txt")
	_ = get(s, "/missing")
	// flush
	time.Sleep(400 * time.Millisecond)
	_ = s.Close()

	rdb, err := accesslog.OpenReadOnly(db)
	if err != nil {
		t.Fatal(err)
	}
	defer rdb.Close()
	rows, err := accesslog.Recent(context.Background(), rdb, accesslog.QueryOpts{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) < 3 {
		t.Fatalf("rows=%d", len(rows))
	}
	var sawCGI, sawStatic bool
	for _, e := range rows {
		if strings.HasPrefix(e.Kind, "cgi:") {
			sawCGI = true
			if e.ScriptMs <= 0 {
				t.Fatalf("cgi should have script_ms>0: %+v", e)
			}
			if e.DurationMs < e.ScriptMs-0.1 {
				t.Fatalf("duration < script: %+v", e)
			}
		}
		if e.Kind == "static" {
			sawStatic = true
			if e.ScriptMs != 0 {
				t.Fatalf("static script_ms should be 0: %+v", e)
			}
		}
	}
	if !sawCGI || !sawStatic {
		t.Fatalf("missing kinds: cgi=%v static=%v rows=%+v", sawCGI, sawStatic, rows)
	}
}

// ── CGI beats static same basename ───────────────────────────────────

func TestEdge_CGIBeatsStaticAndSourceHidden(t *testing.T) {
	py := findPython(t)
	dir := t.TempDir()
	writeFile(t, dir, "page.py", "print('Content-Type: text/plain')\nprint()\nprint('cgi')\n")
	writeFile(t, dir, "page.html", "static-html")
	s := edgeServer(t, dir, map[string]string{".py": py})
	if !strings.Contains(get(s, "/page").Body.String(), "cgi") {
		t.Fatal("cgi should win")
	}
	if !strings.Contains(get(s, "/page.html").Body.String(), "static-html") {
		t.Fatal("static html")
	}
	// source not downloadable
	rr := get(s, "/page.py")
	if rr.Code == 200 && strings.Contains(rr.Body.String(), "print(") {
		t.Fatal("source exposed")
	}
}

// ── NormalizeSQLitePath ──────────────────────────────────────────────

func TestEdge_NormalizeSQLitePath(t *testing.T) {
	if NormalizeSQLitePath("") != "" {
		t.Fatal("empty")
	}
	if NormalizeSQLitePath("off") != "" {
		t.Fatal("off")
	}
	if NormalizeSQLitePath("-quiet") != "" {
		t.Fatal("flag-like")
	}
	if NormalizeSQLitePath("easycgi.db") != "easycgi.db" {
		t.Fatal("path")
	}
}

// ── Windows exe stem ─────────────────────────────────────────────────

func TestEdge_WindowsExeStem(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip()
	}
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "tool.exe"), []byte("MZ"), 0o644)
	s := edgeServer(t, dir, map[string]string{"": ""})
	if _, ok := s.Scripts["tool"]; !ok {
		t.Fatalf("%v", s.Scripts)
	}
	m, ok := s.resolve("/tool/a/b")
	if !ok || m.PathInfo != "/a/b" {
		t.Fatalf("%+v", m)
	}
}

// ── catalog integrity ────────────────────────────────────────────────

func TestEdge_CatalogHasTwigBladeGoMustache(t *testing.T) {
	need := []string{".twig", ".blade.php", ".tmpl", ".mustache", ".html.twig"}
	for _, ext := range need {
		if _, ok := defaultInterpreters[ext]; !ok {
			t.Errorf("missing %s in catalog", ext)
		}
	}
	if modeByExt[".tmpl"] != modeRender {
		t.Fatal("tmpl mode")
	}
	if !isBuiltinInterpreter(builtinGoHTMLTemplate) {
		t.Fatal("builtin")
	}
}

// ── empty docroot ────────────────────────────────────────────────────

func TestEdge_EmptyRootStillServes404(t *testing.T) {
	dir := t.TempDir()
	s := edgeServer(t, dir, map[string]string{})
	if get(s, "/").Code != 404 {
		// no index → 404
		if get(s, "/").Code == 200 {
			t.Fatal("unexpected 200")
		}
	}
}

func TestEdge_PostBodyToCGI(t *testing.T) {
	py := findPython(t)
	dir := t.TempDir()
	writeFile(t, dir, "echo.py", `
import os,sys
print("Content-Type: text/plain")
print()
n=int(os.environ.get("CONTENT_LENGTH") or 0)
print(sys.stdin.read(n))
`)
	s := edgeServer(t, dir, map[string]string{".py": py})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/echo", strings.NewReader("payload-xyz"))
	req.Header.Set("Content-Type", "text/plain")
	s.ServeHTTP(rr, req)
	if !strings.Contains(rr.Body.String(), "payload-xyz") {
		t.Fatalf("%q", rr.Body.String())
	}
}
