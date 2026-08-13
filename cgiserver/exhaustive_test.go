package cgiserver

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// ── helpers ──────────────────────────────────────────────────────────

func testServer(t *testing.T, dir string, interps map[string]string) *Server {
	t.Helper()
	s := New()
	s.DocumentRoot = dir
	s.AccessLog = false
	if interps == nil {
		interps = map[string]string{".py": "python3", ".php": "php", ".erb": "erb", "": ""}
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

func allScriptInterps() map[string]string {
	m := map[string]string{"": ""}
	for ext := range defaultInterpreters {
		m[ext] = "fake-" + ext
		if ext == "" {
			m[ext] = ""
		}
	}
	return m
}

// ── catalog integrity ────────────────────────────────────────────────

func TestLanguageCatalogNoDuplicateExts(t *testing.T) {
	seen := map[string]string{}
	for _, lang := range languages {
		if lang.Label == "" {
			t.Error("language with empty label")
		}
		if len(lang.Exts) == 0 {
			t.Errorf("%s: no extensions", lang.Label)
		}
		for _, ext := range lang.Exts {
			if ext != "" && !strings.HasPrefix(ext, ".") {
				t.Errorf("%s: ext %q must start with dot", lang.Label, ext)
			}
			if ext != strings.ToLower(ext) {
				t.Errorf("%s: ext %q must be lowercase", lang.Label, ext)
			}
			if prev, ok := seen[ext]; ok {
				t.Errorf("duplicate ext %q: %s and %s", ext, prev, lang.Label)
			}
			seen[ext] = lang.Label
		}
	}
	if _, ok := seen[""]; !ok {
		t.Error("missing bare-executable entry")
	}
}

func TestDefaultInterpretersBuilt(t *testing.T) {
	if len(defaultInterpreters) < 20 {
		t.Fatalf("expected rich catalog, got %d exts", len(defaultInterpreters))
	}
	for _, ext := range []string{".py", ".php", ".phtml", ".erb", ".ejs", ".j2", ".cgi"} {
		if _, ok := defaultInterpreters[ext]; !ok {
			t.Errorf("missing %s in defaultInterpreters", ext)
		}
	}
}

// ── path cleaning & safety ───────────────────────────────────────────

func TestCleanURLPath(t *testing.T) {
	cases := map[string]string{
		"":              "/",
		"/":             "/",
		"/foo":          "/foo",
		"/foo/":         "/foo",
		"/foo/../bar":   "/bar",
		"/./foo//bar":   "/foo/bar",
		"foo":           "/foo",
		"/foo/./bar/..": "/foo",
	}
	for in, want := range cases {
		if g := cleanURLPath(in); g != want {
			t.Errorf("cleanURLPath(%q)=%q want %q", in, g, want)
		}
	}
}

func TestIsSafePathTraversal(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "a", "b.txt")
	if err := os.MkdirAll(filepath.Dir(inside), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !isSafePath(root, inside) {
		t.Error("inside should be safe")
	}
	if isSafePath(root, filepath.Join(root, "..", "etc", "passwd")) {
		t.Error("traversal should be unsafe")
	}
	if isSafePath(root, filepath.Join(root, "a", "..", "..", "outside")) {
		t.Error("nested traversal unsafe")
	}
}

// ── indexing ─────────────────────────────────────────────────────────

func TestIndexSkipsHiddenAndVendor(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "ok.py", "x")
	writeFile(t, dir, ".hidden.py", "x")
	writeFile(t, dir, ".git/config.py", "x")
	writeFile(t, dir, "node_modules/pkg/x.py", "x")
	writeFile(t, dir, "vendor/lib/x.py", "x")
	writeFile(t, dir, "__pycache__/x.py", "x")
	writeFile(t, dir, "static.css", "body{}")

	s := testServer(t, dir, map[string]string{".py": "python3"})
	if len(s.Scripts) != 1 {
		t.Fatalf("expected only ok.py, got %#v", s.Scripts)
	}
	if _, ok := s.Scripts["ok"]; !ok {
		t.Fatal("missing ok")
	}
}

func TestIndexUnknownExtNotScript(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.html", "<p>")
	writeFile(t, dir, "b.txt", "t")
	writeFile(t, dir, "c.py", "print(1)")
	s := testServer(t, dir, map[string]string{".py": "python3"})
	if len(s.Scripts) != 1 {
		t.Fatalf("got %#v", s.Scripts)
	}
}

func TestIndexMultipleConflicts(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "x.py", "1")
	writeFile(t, dir, "x.php", "2")
	writeFile(t, dir, "y.py", "3")
	writeFile(t, dir, "y.erb", "4")
	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{".py": "p", ".php": "p", ".erb": "e"}
	err := s.indexScripts()
	if err == nil {
		t.Fatal("expected conflicts")
	}
	msg := err.Error()
	if !strings.Contains(msg, "/x") || !strings.Contains(msg, "/y") {
		t.Fatalf("error should list both routes: %s", msg)
	}
}

func TestIndexDeepNesting(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a/b/c/d/e.py", "#")
	s := testServer(t, dir, map[string]string{".py": "python3"})
	if _, ok := s.Scripts["a/b/c/d/e"]; !ok {
		t.Fatalf("missing deep route: %#v", s.Scripts)
	}
}

func TestPrepareInvalidRoot(t *testing.T) {
	s := New()
	s.DocumentRoot = filepath.Join(t.TempDir(), "nope")
	if err := s.Prepare(); err == nil {
		t.Fatal("expected error for missing root")
	}
	// file not dir
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	s2 := New()
	s2.DocumentRoot = f
	if err := s2.Prepare(); err == nil {
		t.Fatal("expected error for file root")
	}
}

// ── resolve matrix ───────────────────────────────────────────────────

func TestResolveMatrix(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"index.py":         "idx",
		"foo.py":           "foo",
		"foo/bar.py":       "bar",
		"foo/index.py":     "fooidx", // coexists with foo.py
		"app/index.py":     "appidx",
		"api/v1/users.py":  "users",
		"onlyindex/index.py": "oi",
	}
	for name, body := range files {
		writeFile(t, dir, name, body)
	}
	s := testServer(t, dir, map[string]string{".py": "python3"})

	type want struct {
		stem string
		info string
		ok   bool
	}
	cases := map[string]want{
		"/":                {stem: "index", info: ""},
		"/index":           {stem: "index", info: ""},
		"/foo":             {stem: "foo", info: ""}, // exact beats foo/index
		"/foo/":            {stem: "foo", info: ""}, // cleaned to /foo
		"/foo/bar":         {stem: "foo/bar", info: ""},
		"/foo/bar/baz":     {stem: "foo/bar", info: "/baz"},
		"/foo/other":       {stem: "foo", info: "/other"},
		"/foo/other/x":     {stem: "foo", info: "/other/x"},
		"/app":             {stem: "app/index", info: ""},
		"/app/":            {stem: "app/index", info: ""},
		"/app/extra":       {ok: false}, // no app.py, no PATH_INFO on index
		"/api/v1/users":    {stem: "api/v1/users", info: ""},
		"/api/v1/users/1":  {stem: "api/v1/users", info: "/1"},
		"/onlyindex":       {stem: "onlyindex/index", info: ""},
		"/missing":         {ok: false},
		"/foo/bar.py":      {stem: "foo/bar", info: ".py"}, // odd but path-info after stem? 
		// Actually stem "foo/bar" matches prefix of segments foo, bar.py — segments are ["foo","bar.py"]
		// exact foo/bar.py no; foo no match for "foo" wait foo exists! stem foo, info=/bar.py
	}

	// Fix the bar.py case expectation — segments ["foo","bar.py"], longest exact is "foo"
	cases["/foo/bar.py"] = want{stem: "foo", info: "/bar.py"}

	for url, w := range cases {
		m, ok := s.resolve(cleanURLPath(url))
		if !w.ok && w.stem == "" {
			// use ok field: zero want means miss only if stem empty and we set ok false explicitly
		}
		if w.stem == "" && !w.ok {
			if ok {
				t.Errorf("%s: want miss, got %+v", url, m)
			}
			continue
		}
		// default ok true when stem set
		if w.stem != "" {
			if !ok {
				t.Errorf("%s: want hit %s, got miss", url, w.stem)
				continue
			}
			if m.Stem != w.stem || m.PathInfo != w.info {
				t.Errorf("%s: got stem=%q info=%q want stem=%q info=%q",
					url, m.Stem, m.PathInfo, w.stem, w.info)
			}
			if m.ScriptName != "/"+w.stem {
				t.Errorf("%s: ScriptName=%q", url, m.ScriptName)
			}
		}
	}
}

func TestResolveExactBeatsIndex(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "blog.py", "exact")
	writeFile(t, dir, "blog/index.py", "index")
	s := testServer(t, dir, map[string]string{".py": "p"})
	m, ok := s.resolve("/blog")
	if !ok || m.Stem != "blog" {
		t.Fatalf("want blog exact, got ok=%v %+v", ok, m)
	}
}

func TestResolveIndexOnlyDirectory(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "docs/index.py", "d")
	s := testServer(t, dir, map[string]string{".py": "p"})
	m, ok := s.resolve("/docs")
	if !ok || m.Stem != "docs/index" {
		t.Fatalf("got %+v ok=%v", m, ok)
	}
	// PATH_INFO on directory index is not supported (no docs.py)
	if _, ok := s.resolve("/docs/page"); ok {
		t.Fatal("should not attach PATH_INFO to index")
	}
}

// ── CGI env ──────────────────────────────────────────────────────────

func TestCGIEnvContents(t *testing.T) {
	s := New()
	s.DocumentRoot = "/doc"
	r := httptest.NewRequest("POST", "/hello/world?a=1&b=2", strings.NewReader("body"))
	r.Header.Set("Content-Type", "application/json")
	r.SetBasicAuth("alice", "secret")
	m := routeMatch{
		ScriptPath: "/doc/hello.py",
		Stem:       "hello",
		PathInfo:   "/world",
		ScriptName: "/hello",
	}
	env := s.cgiEnv(r, m, ".php")
	got := map[string]string{}
	for _, e := range env {
		parts := strings.SplitN(e, "=", 2)
		got[parts[0]] = parts[1]
	}
	checks := map[string]string{
		"SCRIPT_FILENAME":   "/doc/hello.py",
		"SCRIPT_NAME":       "/hello",
		"PATH_INFO":         "/world",
		"REMOTE_USER":       "alice",
		"REQUEST_METHOD":    "POST",
		"QUERY_STRING":      "a=1&b=2",
		"REDIRECT_STATUS":   "200",
		"CONTENT_TYPE":      "application/json",
		"DOCUMENT_ROOT":     "/doc",
		"GATEWAY_INTERFACE": "CGI/1.1",
	}
	for k, v := range checks {
		if got[k] != v {
			t.Errorf("%s=%q want %q", k, got[k], v)
		}
	}
	if !strings.Contains(got["CONTENT_LENGTH"], "4") {
		t.Errorf("CONTENT_LENGTH=%q", got["CONTENT_LENGTH"])
	}
	if got["PATH_TRANSLATED"] == "" {
		t.Error("missing PATH_TRANSLATED")
	}
}

func TestCGIEnvNoRedirectForPython(t *testing.T) {
	s := New()
	r := httptest.NewRequest("GET", "/", nil)
	env := s.cgiEnv(r, routeMatch{ScriptPath: "x.py", ScriptName: "/x"}, ".py")
	for _, e := range env {
		if strings.HasPrefix(e, "REDIRECT_STATUS=") {
			t.Fatal("python should not get REDIRECT_STATUS")
		}
	}
}

// ── writeCGIOrHTML edge cases ────────────────────────────────────────

func TestWriteCGIOrHTML_Empty(t *testing.T) {
	rr := httptest.NewRecorder()
	if err := writeCGIOrHTML(rr, []byte("  \n  ")); err != nil {
		t.Fatal(err)
	}
	if rr.Code != http.StatusNoContent {
		t.Fatalf("code=%d", rr.Code)
	}
}

func TestWriteCGIOrHTML_LFOnlyHeaders(t *testing.T) {
	rr := httptest.NewRecorder()
	out := "Content-Type: text/plain\n\nhello"
	if err := writeCGIOrHTML(rr, []byte(out)); err != nil {
		t.Fatal(err)
	}
	if rr.Body.String() != "hello" {
		t.Fatalf("body=%q", rr.Body.String())
	}
	if rr.Header().Get("Content-Type") != "text/plain" {
		t.Fatalf("ct=%q", rr.Header().Get("Content-Type"))
	}
}

func TestWriteCGIOrHTML_Location(t *testing.T) {
	rr := httptest.NewRecorder()
	out := "Status: 302 Found\r\nLocation: /elsewhere\r\n\r\n"
	if err := writeCGIOrHTML(rr, []byte(out)); err != nil {
		t.Fatal(err)
	}
	if rr.Code != 302 {
		t.Fatalf("code=%d", rr.Code)
	}
	if rr.Header().Get("Location") != "/elsewhere" {
		t.Fatalf("loc=%q", rr.Header().Get("Location"))
	}
}

func TestLooksLikeCGIHeaders_FalsePositives(t *testing.T) {
	if looksLikeCGIHeaders([]byte("<html>Note: hi</html>")) {
		t.Error("html should not look like headers")
	}
	if looksLikeCGIHeaders([]byte("{\"a\": 1}")) {
		t.Error("json object should not look like headers")
	}
	if looksLikeCGIHeaders([]byte("[1,2,3]")) {
		t.Error("json array should not look like headers")
	}
	// Known edge case: a body that starts with "Word: rest" looks like a header.
	// Real HTML/JSON almost never does; CGI scripts that print headers are fine.
	if !looksLikeCGIHeaders([]byte("Content-Type: text/html\n\n")) {
		t.Error("real CGI header should match")
	}
}

// ── HTTP handler: static, 404, path traversal ────────────────────────

func TestServeHTTP_StaticAnd404(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "hi.html", "<b>hi</b>")
	writeFile(t, dir, "x.py", "print('Content-Type: text/plain')\nprint()\nprint('py')\n")
	s := testServer(t, dir, map[string]string{".py": "python-not-used-for-static"})

	// static
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/hi.html", nil))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "hi") {
		t.Fatalf("static: code=%d body=%q", rr.Code, rr.Body.String())
	}

	// 404 (HTML error page)
	rr = httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/nope", nil))
	if rr.Code != 404 {
		t.Fatalf("404: code=%d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "404") {
		t.Fatalf("404 page body=%q", rr.Body.String())
	}

	// traversal attempt → 404 (not found inside root)
	rr = httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/../../etc/passwd", nil))
	if rr.Code != 404 {
		t.Fatalf("traversal: code=%d body=%q", rr.Code, rr.Body.String())
	}
}

// ── render mode with fake CLI ────────────────────────────────────────

func TestRunRender_FakeCLI(t *testing.T) {
	dir := t.TempDir()
	// Fake "renderer": a small script that prints HTML using env
	var fake string
	if runtime.GOOS == "windows" {
		// Use python as fake render CLI if available
		py, err := exec.LookPath("python3")
		if err != nil {
			py, err = exec.LookPath("python")
		}
		if err != nil {
			t.Skip("no python for fake renderer")
		}
		fake = py
		// We'll pass a .py helper as the "template" — but runRender does bin + args=[script]
		// So bin should be a program that reads the file and prints HTML.
		// Use python -c via a wrapper script file.
		wrapper := filepath.Join(dir, "render_wrap.py")
		// Actually Args are [scriptPath]. So fake binary receives script path as argv[1].
		// Create a python script that is the "interpreter":
		// We'll set Interpreters[".erb"] = python and script is .erb that python can't run...
		// Better: write a tiny Go-less approach — shell.
		// Use python as interpreter and .erb file content is python that prints? No — modeRender runs `bin script`.
		// Create wrap.py that reads argv[1] and prints it with a marker + QUERY_STRING
		content := `
import sys, os
path = sys.argv[1]
print("<html>FILE=" + os.path.basename(path) + " QS=" + os.environ.get("QUERY_STRING","") + "</html>")
`
		if err := os.WriteFile(wrapper, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		// Use: python wrap.py is wrong — we need single binary.
		// Put wrap as the interpreter path: python with Args style...
		// runRender: exec.Command(bin, args...) where args=[script]
		// So if bin is python and we need wrap — change to bin=python args=[wrap, script] not supported.
		//
		// Instead make the "template" a file and bin a .cmd that echoes.
		cmdPath := filepath.Join(dir, "fake-render.cmd")
		// %1 is script path
		cmdBody := "@echo off\r\necho ^<html^>rendered:%~nx1 qs:%QUERY_STRING%^</html^>\r\n"
		if err := os.WriteFile(cmdPath, []byte(cmdBody), 0o755); err != nil {
			t.Fatal(err)
		}
		fake = cmdPath
	} else {
		sh := filepath.Join(dir, "fake-render")
		script := "#!/bin/sh\necho \"<html>rendered:$(basename \"$1\") qs:$QUERY_STRING</html>\"\n"
		if err := os.WriteFile(sh, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		fake = sh
	}

	tpl := filepath.Join(dir, "page.erb")
	if err := os.WriteFile(tpl, []byte("ignored"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{".erb": fake}
	s.Scripts = map[string]string{"page": tpl}

	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/page?foo=bar", nil)
	s.ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("code=%d body=%q", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if !strings.Contains(body, "rendered:page.erb") {
		t.Fatalf("body=%q", body)
	}
	if !strings.Contains(rr.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("ct=%q", rr.Header().Get("Content-Type"))
	}
	// QUERY_STRING may or may not appear depending on shell env passing on Windows cmd
	t.Logf("body=%s", body)
}

// ── real Python CGI integration ──────────────────────────────────────

func findPython(t *testing.T) string {
	t.Helper()
	for _, n := range []string{"python3", "python"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	t.Skip("python not on PATH")
	return ""
}

func TestIntegration_PythonCGI(t *testing.T) {
	py := findPython(t)
	dir := t.TempDir()
	script := `#!/usr/bin/env python3
import os, sys
print("Content-Type: text/plain")
print("X-Test: 1")
print()
print("method=" + os.environ.get("REQUEST_METHOD", ""))
print("path_info=" + os.environ.get("PATH_INFO", ""))
print("query=" + os.environ.get("QUERY_STRING", ""))
print("script=" + os.environ.get("SCRIPT_NAME", ""))
body = sys.stdin.read()
print("body=" + body)
`
	writeFile(t, dir, "api.py", script)
	writeFile(t, dir, "index.py", `
print("Content-Type: text/plain")
print()
print("index-ok")
`)

	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{".py": py}
	if err := s.resolveDocumentRoot(); err != nil {
		t.Fatal(err)
	}
	if err := s.indexScripts(); err != nil {
		t.Fatal(err)
	}

	// GET with PATH_INFO + query
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/items/5?q=1", nil)
	s.ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("GET code=%d body=%q", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	for _, want := range []string{"method=GET", "path_info=/items/5", "query=q=1", "script=/api"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in %q", want, body)
		}
	}
	if rr.Header().Get("X-Test") != "1" {
		t.Errorf("X-Test=%q", rr.Header().Get("X-Test"))
	}

	// POST body
	rr = httptest.NewRecorder()
	req = httptest.NewRequest("POST", "/api", strings.NewReader(`{"n":1}`))
	req.Header.Set("Content-Type", "application/json")
	s.ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("POST code=%d body=%q", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `body={"n":1}`) {
		t.Errorf("POST body echo: %q", rr.Body.String())
	}

	// index
	rr = httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(rr.Body.String(), "index-ok") {
		t.Errorf("index: %q", rr.Body.String())
	}
}

func TestIntegration_PythonFailure(t *testing.T) {
	py := findPython(t)
	dir := t.TempDir()
	writeFile(t, dir, "bad.py", "import sys\nsys.stderr.write('boom\\n')\nsys.exit(1)\n")
	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{".py": py}
	_ = s.resolveDocumentRoot()
	_ = s.indexScripts()
	rr := httptest.NewRecorder()
	// Discard noisy cgi logs by still running — expect non-success CGI outcome
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/bad", nil))
	// net/http/cgi typically yields 500 when the process fails without headers
	if rr.Code == 200 {
		t.Fatalf("expected failure status, got 200 body=%q", rr.Body.String())
	}
}

// ── real ERB if available ────────────────────────────────────────────

func TestIntegration_ERB(t *testing.T) {
	erb, err := exec.LookPath("erb")
	if err != nil {
		t.Skip("erb not on PATH")
	}
	dir := t.TempDir()
	writeFile(t, dir, "t.erb", `<p><%= 1+1 %></p><p><%= ENV['QUERY_STRING'] %></p>`)
	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{".erb": erb}
	_ = s.resolveDocumentRoot()
	_ = s.indexScripts()
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/t?x=9", nil))
	if rr.Code != 200 {
		t.Fatalf("code=%d body=%q", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "<p>2</p>") {
		t.Fatalf("body=%q", rr.Body.String())
	}
	if !strings.Contains(rr.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("ct=%q", rr.Header().Get("Content-Type"))
	}
}

// ── PHP if available ─────────────────────────────────────────────────

func TestIntegration_PHP(t *testing.T) {
	var php string
	for _, n := range []string{"php-cgi", "php"} {
		if p, err := exec.LookPath(n); err == nil {
			php = p
			break
		}
	}
	if php == "" {
		t.Skip("php not on PATH")
	}
	dir := t.TempDir()
	// PHP CGI: use header() — echoing "Content-Type:" becomes body text under php-cgi.
	writeFile(t, dir, "plain.php", `<?php
header("Content-Type: text/plain");
echo "php-plain ";
echo getenv("QUERY_STRING");
`)

	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{".php": php, ".phtml": php}
	_ = s.resolveDocumentRoot()
	_ = s.indexScripts()

	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/plain?z=1", nil))
	t.Logf("php plain: code=%d ct=%q body=%q", rr.Code, rr.Header().Get("Content-Type"), rr.Body.String())
	if rr.Code != 200 {
		t.Fatalf("php failed: %d %q", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "php-plain") {
		t.Fatalf("body=%q", rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "z=1") {
		t.Fatalf("expected query in body: %q", rr.Body.String())
	}
}

// ── buildProcEnv ─────────────────────────────────────────────────────

func TestBuildProcEnvOverride(t *testing.T) {
	s := New()
	s.InheritEnv = []string{"PATH"}
	env := s.buildProcEnv([]string{"FOO=bar", "PATH=/custom"})
	m := map[string]string{}
	for _, e := range env {
		p := strings.SplitN(e, "=", 2)
		m[p[0]] = p[1]
	}
	if m["FOO"] != "bar" {
		t.Fatalf("FOO=%q", m["FOO"])
	}
	// Extra may append Windows Unix-tool dirs after the override value.
	if !strings.HasPrefix(m["PATH"], "/custom") {
		t.Fatalf("PATH should start with override, got %q", m["PATH"])
	}
}

func TestAppendWindowsUnixToolPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip()
	}
	// Empty PATH still gets known dirs that exist.
	got := appendWindowsUnixToolPath("")
	if got == "" {
		// No MSYS/Git installed — OK
		t.Skip("no MSYS/Git tool dirs present")
	}
	// Prepending-only: existing entries stay first.
	withNode := `C:\Program Files\nodejs` + string(os.PathListSeparator) + got
	again := appendWindowsUnixToolPath(withNode)
	if !strings.HasPrefix(strings.ToLower(again), strings.ToLower(`C:\Program Files\nodejs`)) {
		t.Fatalf("native path should stay first: %q", again)
	}
	// Idempotent — no duplicate msys64\usr\bin
	if strings.Count(strings.ToLower(again), `\msys64\usr\bin`) > 1 {
		t.Fatalf("duplicate msys path: %q", again)
	}
}

// ── concurrent ServeHTTP smoke ───────────────────────────────────────

func TestConcurrentStatic(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "f.txt", "data")
	s := testServer(t, dir, map[string]string{})
	// no scripts — static only
	const n = 32
	errc := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() {
			rr := httptest.NewRecorder()
			s.ServeHTTP(rr, httptest.NewRequest("GET", "/f.txt", nil))
			if rr.Code != 200 || rr.Body.String() != "data" {
				errc <- fmt.Errorf("code=%d body=%q", rr.Code, rr.Body.String())
				return
			}
			errc <- nil
		}()
	}
	for i := 0; i < n; i++ {
		if err := <-errc; err != nil {
			t.Error(err)
		}
	}
}

// ── examples directory (if present) ──────────────────────────────────

func TestExamplesTreeIfPresent(t *testing.T) {
	// repo examples/ relative to module
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	ex := filepath.Join(root, "examples")
	if st, err := os.Stat(ex); err != nil || !st.IsDir() {
		t.Skip("examples/ not found")
	}
	s := New()
	s.DocumentRoot = ex
	// quiet discovery
	old := os.Stderr
	r, w, _ := os.Pipe()
	os.Stderr = w
	err = s.Prepare()
	w.Close()
	os.Stderr = old
	io.Copy(io.Discard, r)
	if err != nil {
		t.Fatal(err)
	}
	routes := s.Routes()
	for _, need := range []string{"index", "hello", "api/echo"} {
		if _, ok := routes[need]; !ok {
			t.Errorf("examples missing route %s; have %v", need, keys(routes))
		}
	}
}

func keys(m map[string]string) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	return k
}

// silence unused import if any
var _ = bytes.MinRead
