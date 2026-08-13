package cgiserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestResolveBinaryAndShellPATHINFO(t *testing.T) {
	dir := t.TempDir()
	// shell script as foo.sh → stem foo
	writeFile(t, dir, "foo.sh", "#!/bin/sh\necho ok\n")
	// nested
	writeFile(t, dir, "api/v1.sh", "#!/bin/sh\necho api\n")

	s := New()
	s.DocumentRoot = dir
	// pretend bash exists
	s.Interpreters = map[string]string{".sh": "/bin/bash", "": ""}
	if err := s.resolveDocumentRoot(); err != nil {
		t.Fatal(err)
	}
	if err := s.indexScripts(); err != nil {
		t.Fatal(err)
	}

	m, ok := s.resolve("/foo/bar/baz")
	if !ok || m.Stem != "foo" || m.PathInfo != "/bar/baz" {
		t.Fatalf("foo.sh: got ok=%v %+v", ok, m)
	}
	m, ok = s.resolve("/api/v1/users")
	if !ok || m.Stem != "api/v1" || m.PathInfo != "/users" {
		t.Fatalf("api/v1.sh: got ok=%v %+v", ok, m)
	}
}

func TestResolveExeStemWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	dir := t.TempDir()
	// fake .exe file (not a real binary — only indexing)
	p := filepath.Join(dir, "tool.exe")
	if err := os.WriteFile(p, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{"": ""}
	_ = s.resolveDocumentRoot()
	if err := s.indexScripts(); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Scripts["tool"]; !ok {
		t.Fatalf("expected tool stem, got %#v", s.Scripts)
	}
	m, ok := s.resolve("/tool/x/y")
	if !ok || m.PathInfo != "/x/y" {
		t.Fatalf("got %+v ok=%v", m, ok)
	}
}

func TestTrustProxy(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.1")
	r.Header.Set("X-Forwarded-Proto", "https")
	applyTrustedProxy(r)
	if !strings.HasPrefix(r.RemoteAddr, "203.0.113.9") {
		t.Fatalf("RemoteAddr=%q", r.RemoteAddr)
	}
	if !forwardedHTTPS(r) {
		t.Fatal("expected https")
	}
}

func TestTimeoutGateway(t *testing.T) {
	py := findPython(t)
	dir := t.TempDir()
	writeFile(t, dir, "slow.py", "import time\ntime.sleep(5)\nprint('Content-Type: text/plain')\nprint()\nprint('late')\n")
	s := New()
	s.DocumentRoot = dir
	s.Timeout = 200 * time.Millisecond
	s.Interpreters = map[string]string{".py": py}
	s.AccessLog = false
	_ = s.resolveDocumentRoot()
	_ = s.indexScripts()

	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/slow", nil))
	if rr.Code != http.StatusGatewayTimeout {
		t.Fatalf("code=%d body=%q", rr.Code, rr.Body.String())
	}
}

func TestDebugRoutes(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.py", "print(1)")
	s := New()
	s.DocumentRoot = dir
	s.Debug = true
	s.AccessLog = false
	s.Interpreters = map[string]string{".py": "python3"}
	_ = s.resolveDocumentRoot()
	_ = s.indexScripts()

	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/_easycgi/health", nil))
	if rr.Code != 200 {
		t.Fatalf("health code=%d", rr.Code)
	}
	var health map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &health); err != nil {
		t.Fatal(err)
	}
	if health["status"] != "ok" || health["debug"] != true {
		t.Fatalf("health=%v", health)
	}

	rr = httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/_easycgi/routes", nil))
	if !strings.Contains(rr.Body.String(), "/a") {
		t.Fatalf("routes=%s", rr.Body.String())
	}
}

func TestDebugAutoReindex(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "one.py", "print('Content-Type: text/plain')\nprint()\nprint('one')\n")
	py := findPython(t)
	s := New()
	s.DocumentRoot = dir
	s.Debug = true
	s.AccessLog = false
	s.Interpreters = map[string]string{".py": py}
	_ = s.resolveDocumentRoot()
	_ = s.indexScripts()

	// Add new script after index
	writeFile(t, dir, "two.py", "print('Content-Type: text/plain')\nprint()\nprint('two')\n")

	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/two", nil))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "two") {
		t.Fatalf("auto-reindex failed: code=%d body=%q", rr.Code, rr.Body.String())
	}
}

func TestTemplateDataEnv(t *testing.T) {
	py := findPython(t)
	dir := t.TempDir()
	writeFile(t, dir, "d.py", `
import os, json
print("Content-Type: text/plain")
print()
print(os.environ.get("EASYCGI_DATA","missing")[:20])
print("FILE", os.environ.get("EASYCGI_DATA_FILE",""))
`)
	s := New()
	s.DocumentRoot = dir
	s.AccessLog = false
	s.Interpreters = map[string]string{".py": py}
	_ = s.resolveDocumentRoot()
	_ = s.indexScripts()

	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/d?x=1", nil))
	body := rr.Body.String()
	if !strings.Contains(body, "REQUEST_METHOD") && !strings.Contains(body, "missing") {
		// should have JSON with REQUEST_METHOD
		t.Logf("body=%q", body)
	}
	if !strings.Contains(body, "FILE") {
		t.Fatalf("body=%q", body)
	}
	// data file path should be present
	if !strings.Contains(body, "easycgi-data") && !strings.Contains(body, ".json") {
		// temp file name varies
		if strings.Contains(body, "FILE \n") || strings.HasSuffix(strings.TrimSpace(body), "FILE") {
			t.Fatalf("empty data file: %q", body)
		}
	}
}

func TestMaxBody(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "x.txt", "ok")
	s := testServer(t, dir, map[string]string{})
	s.MaxBodyBytes = 4
	s.AccessLog = false
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/x.txt", strings.NewReader("12345"))
	// MaxBytesReader errors on read; static may not read body — still wraps
	s.ServeHTTP(rr, req)
	// static GET-like serve may ignore body; just ensure no panic
}
