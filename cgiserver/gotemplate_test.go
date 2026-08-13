package cgiserver

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoHTMLTemplateBuiltin(t *testing.T) {
	dir := t.TempDir()
	tmpl := filepath.Join(dir, "hi.tmpl")
	body := `<p>Hi {{.name}}</p><p>PI={{.PATH_INFO}}</p>`
	if err := os.WriteFile(tmpl, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	s := New()
	s.DocumentRoot = dir
	s.AccessLog = false
	s.SQLitePath = ""
	s.SecurityHeaders = false
	// Force builtin registration
	s.Interpreters = map[string]string{
		".tmpl": builtinGoHTMLTemplate,
	}
	if err := s.resolveDocumentRoot(); err != nil {
		t.Fatal(err)
	}
	if err := s.indexScripts(); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Scripts["hi"]; !ok {
		t.Fatalf("scripts=%v", s.Scripts)
	}

	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/hi/there?name=Ada", nil)
	s.ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("code=%d body=%q", rr.Code, rr.Body.String())
	}
	out := rr.Body.String()
	if !strings.Contains(out, "Hi Ada") {
		t.Fatalf("missing name: %q", out)
	}
	if !strings.Contains(out, "PI=/there") {
		t.Fatalf("missing path info: %q", out)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("ct=%q", ct)
	}
}

func TestDetectCompoundExt(t *testing.T) {
	if g := detectScriptExt("views/home.blade.php"); g != ".blade.php" {
		t.Fatalf("blade got %q", g)
	}
	if g := detectScriptExt("x.html.twig"); g != ".html.twig" {
		t.Fatalf("twig got %q", g)
	}
	if g := detectScriptExt("a.mustache"); g != ".mustache" {
		t.Fatalf("mustache got %q", g)
	}
	if g := toRouteStem("views/home.blade.php", ".blade.php"); g != "views/home" {
		t.Fatalf("stem %q", g)
	}
}

func TestBuiltinAlwaysRegistered(t *testing.T) {
	s := New()
	s.DocumentRoot = t.TempDir()
	s.Quiet = true
	if err := s.discoverInterpreters(); err != nil {
		t.Fatal(err)
	}
	if s.Interpreters[".tmpl"] != builtinGoHTMLTemplate {
		t.Fatalf(".tmpl interp=%q", s.Interpreters[".tmpl"])
	}
}
