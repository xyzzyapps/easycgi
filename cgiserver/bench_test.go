package cgiserver

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// BenchmarkStatic measures static file serving throughput.
func BenchmarkStatic(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "x.txt")
	if err := os.WriteFile(path, []byte("hello static payload\n"), 0o644); err != nil {
		b.Fatal(err)
	}
	s := New()
	s.DocumentRoot = dir
	s.AccessLog = false
	s.SQLitePath = ""
	s.SecurityHeaders = false
	s.Interpreters = map[string]string{}
	if err := s.resolveDocumentRoot(); err != nil {
		b.Fatal(err)
	}
	if err := s.indexScripts(); err != nil {
		b.Fatal(err)
	}

	req := httptest.NewRequest("GET", "/x.txt", nil)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rr := httptest.NewRecorder()
		s.ServeHTTP(rr, req)
		if rr.Code != 200 {
			b.Fatalf("code=%d", rr.Code)
		}
	}
}

// BenchmarkCGI measures a trivial Python CGI script (skipped if no python).
func BenchmarkCGI(b *testing.B) {
	py, err := exec.LookPath("python3")
	if err != nil {
		py, err = exec.LookPath("python")
	}
	if err != nil {
		b.Skip("python not available")
	}
	dir := b.TempDir()
	script := filepath.Join(dir, "ping.py")
	body := "print('Content-Type: text/plain')\nprint()\nprint('ok')\n"
	if err := os.WriteFile(script, []byte(body), 0o644); err != nil {
		b.Fatal(err)
	}
	s := New()
	s.DocumentRoot = dir
	s.AccessLog = false
	s.SQLitePath = ""
	s.SecurityHeaders = false
	s.Interpreters = map[string]string{".py": py}
	if err := s.resolveDocumentRoot(); err != nil {
		b.Fatal(err)
	}
	if err := s.indexScripts(); err != nil {
		b.Fatal(err)
	}

	req := httptest.NewRequest("GET", "/ping", nil)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rr := httptest.NewRecorder()
		s.ServeHTTP(rr, req)
		if rr.Code != 200 {
			b.Fatalf("code=%d body=%q", rr.Code, rr.Body.String())
		}
	}
}

// BenchmarkResolve only measures route matching (no process exec).
func BenchmarkResolve(b *testing.B) {
	dir := b.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "a.py"), []byte("#"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "api"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "api", "v1.py"), []byte("#"), 0o644)
	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{".py": "python3"}
	_ = s.resolveDocumentRoot()
	_ = s.indexScripts()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, ok := s.resolve("/api/v1/items/42")
		if !ok {
			b.Fatal("miss")
		}
	}
}
