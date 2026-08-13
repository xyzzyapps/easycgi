package cgiserver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuiltin404Page(t *testing.T) {
	s := New()
	s.DocumentRoot = t.TempDir()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/no-such-page", nil)
	s.ServeHTTP(rr, req)

	if rr.Code != 404 {
		t.Fatalf("code=%d", rr.Code)
	}
	ct := rr.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/html") {
		t.Fatalf("Content-Type=%q", ct)
	}
	body := rr.Body.String()
	for _, want := range []string{"404", "Not Found", "/no-such-page", "easycgi"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	if rr.Header().Get("X-Easycgi-Mode") != "production" {
		t.Fatalf("mode header=%q", rr.Header().Get("X-Easycgi-Mode"))
	}
}

func TestProductionHides500Detail(t *testing.T) {
	s := New()
	s.Debug = false
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/x", nil)
	s.serveError(rr, req, http.StatusInternalServerError, "secret stack trace /path/to/script.py")

	if rr.Code != 500 {
		t.Fatalf("code=%d", rr.Code)
	}
	body := rr.Body.String()
	if strings.Contains(body, "secret stack") || strings.Contains(body, "script.py") {
		t.Fatalf("production leaked detail: %q", body)
	}
	if strings.Contains(body, "Debug detail") {
		t.Fatal("should not show debug section")
	}
	if !strings.Contains(body, "Internal Server Error") {
		t.Fatalf("body=%q", body)
	}
}

func TestDebugShows500Detail(t *testing.T) {
	s := New()
	s.Debug = true
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/x", nil)
	s.serveError(rr, req, http.StatusInternalServerError, "exit status 1: boom at line 3")

	if rr.Code != 500 {
		t.Fatalf("code=%d", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, "boom at line 3") {
		t.Fatalf("debug missing detail: %q", body)
	}
	if !strings.Contains(body, "debug") {
		t.Fatalf("expected debug badge: %q", body)
	}
	if rr.Header().Get("X-Easycgi-Mode") != "debug" {
		t.Fatalf("mode=%q", rr.Header().Get("X-Easycgi-Mode"))
	}
}

func TestJSONProductionNoDetail(t *testing.T) {
	s := New()
	s.Debug = false
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/x", nil)
	req.Header.Set("Accept", "application/json")
	s.serveError(rr, req, 500, "internal secret")

	body := rr.Body.String()
	if strings.Contains(body, "internal secret") || strings.Contains(body, `"detail"`) {
		t.Fatalf("leaked: %q", body)
	}
	if !strings.Contains(body, `"status":500`) {
		t.Fatalf("body=%q", body)
	}
}

func TestJSONDebugIncludesDetail(t *testing.T) {
	s := New()
	s.Debug = true
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/x", nil)
	req.Header.Set("Accept", "application/json")
	s.serveError(rr, req, 500, "full error here")

	body := rr.Body.String()
	if !strings.Contains(body, `"detail":"full error here"`) || !strings.Contains(body, `"debug":true`) {
		t.Fatalf("body=%q", body)
	}
}

func TestErrorJSONWhenAcceptJSON(t *testing.T) {
	s := New()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/missing", nil)
	req.Header.Set("Accept", "application/json")
	s.serveError(rr, req, http.StatusNotFound, "")

	if rr.Code != 404 {
		t.Fatalf("code=%d", rr.Code)
	}
	if !strings.Contains(rr.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("ct=%q", rr.Header().Get("Content-Type"))
	}
	body := rr.Body.String()
	if !strings.Contains(body, `"status":404`) || !strings.Contains(body, `/api/missing`) {
		t.Fatalf("body=%q", body)
	}
}

func TestCustomErrorPageRoot(t *testing.T) {
	dir := t.TempDir()
	custom := `<html><body>custom-404</body></html>`
	if err := os.WriteFile(filepath.Join(dir, "404.html"), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New()
	s.DocumentRoot = dir
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest("GET", "/gone", nil))
	if rr.Code != 404 {
		t.Fatalf("code=%d", rr.Code)
	}
	if rr.Body.String() != custom {
		t.Fatalf("body=%q", rr.Body.String())
	}
}

func TestCustomDebugErrorPagePreferred(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "500.html"), []byte("prod-500"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "500.debug.html"), []byte("debug-500"), 0o644); err != nil {
		t.Fatal(err)
	}

	prod := New()
	prod.DocumentRoot = dir
	prod.Debug = false
	rr := httptest.NewRecorder()
	prod.serveError(rr, httptest.NewRequest("GET", "/x", nil), 500, "secret")
	if rr.Body.String() != "prod-500" {
		t.Fatalf("prod body=%q", rr.Body.String())
	}

	dbg := New()
	dbg.DocumentRoot = dir
	dbg.Debug = true
	rr = httptest.NewRecorder()
	dbg.serveError(rr, httptest.NewRequest("GET", "/x", nil), 500, "secret")
	if rr.Body.String() != "debug-500" {
		t.Fatalf("debug body=%q", rr.Body.String())
	}
}

func TestCustomErrorPageErrorsDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "errors"), 0o755); err != nil {
		t.Fatal(err)
	}
	custom := `<html>err-500</html>`
	if err := os.WriteFile(filepath.Join(dir, "errors", "500.html"), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New()
	s.DocumentRoot = dir
	rr := httptest.NewRecorder()
	s.serveError(rr, httptest.NewRequest("GET", "/x", nil), 500, "ignored when custom")
	if rr.Code != 500 {
		t.Fatalf("code=%d", rr.Code)
	}
	if rr.Body.String() != custom {
		t.Fatalf("body=%q", rr.Body.String())
	}
}

func TestErrorPageEscapesHTML(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/x", nil)
	req.URL.Path = "/<script>alert(1)</script>"
	writeBuiltinError(rr, req, 404, `detail <b>x</b>`, true)
	body := rr.Body.String()
	if strings.Contains(body, "<script>alert") {
		t.Fatal("path not escaped")
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Fatalf("expected escaped path: %q", body)
	}
	if strings.Contains(body, "<b>x</b>") {
		t.Fatal("detail not escaped")
	}
}

func TestCommonStatusBlurbs(t *testing.T) {
	codes := []int{400, 401, 403, 404, 405, 413, 500, 502, 503, 504}
	for _, code := range codes {
		if defaultBlurb(code) == "" {
			t.Errorf("empty blurb for %d", code)
		}
		rr := httptest.NewRecorder()
		writeBuiltinError(rr, httptest.NewRequest("GET", "/", nil), code, "", false)
		if rr.Code != code {
			t.Errorf("code want %d got %d", code, rr.Code)
		}
	}
}
