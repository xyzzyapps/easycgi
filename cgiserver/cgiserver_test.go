package cgiserver

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	mode := os.FileMode(0o644)
	if filepath.Ext(name) == "" {
		mode = 0o755
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestIndexScriptsConflict(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "index.py", "print(1)")
	writeFile(t, dir, "index.php", "<?php")

	s := New()
	s.DocumentRoot = dir
	// Force interpreters present without needing real binaries
	s.Interpreters = map[string]string{
		".py":  "/usr/bin/python3",
		".php": "/usr/bin/php",
		"":     "",
	}

	err := s.indexScripts()
	if err == nil {
		t.Fatal("expected conflict error for index.py + index.php")
	}
}

func TestIndexScriptsOK(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "index.py", "print(1)")
	writeFile(t, dir, "foo.py", "print(2)")
	writeFile(t, dir, "foo/bar.py", "print(3)")
	writeFile(t, dir, "static.txt", "hi") // not a script

	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{
		".py": "/usr/bin/python3",
		"":    "",
	}

	if err := s.indexScripts(); err != nil {
		t.Fatal(err)
	}
	if len(s.Scripts) != 3 {
		t.Fatalf("expected 3 scripts, got %d: %#v", len(s.Scripts), s.Scripts)
	}
	if _, ok := s.Scripts["index"]; !ok {
		t.Error("missing index")
	}
	if _, ok := s.Scripts["foo"]; !ok {
		t.Error("missing foo")
	}
	if _, ok := s.Scripts["foo/bar"]; !ok {
		t.Error("missing foo/bar")
	}
}

func TestResolveLongestMatch(t *testing.T) {
	dir := t.TempDir()
	foo := writeFile(t, dir, "foo.py", "#")
	bar := writeFile(t, dir, "foo/bar.py", "#")
	idx := writeFile(t, dir, "index.py", "#")
	appIdx := writeFile(t, dir, "app/index.py", "#")

	s := New()
	s.DocumentRoot = dir
	s.Interpreters = map[string]string{".py": "/usr/bin/python3", "": ""}
	if err := s.indexScripts(); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		url      string
		wantStem string
		wantInfo string
		wantPath string
	}{
		{"/", "index", "", idx},
		{"/index", "index", "", idx},
		{"/foo", "foo", "", foo},
		{"/foo/bar", "foo/bar", "", bar},          // exact beats parent
		{"/foo/other", "foo", "/other", foo},      // PATH_INFO
		{"/foo/bar/baz", "foo/bar", "/baz", bar},  // parent of deeper
		{"/app", "app/index", "", appIdx},         // directory index
		{"/app/", "app/index", "", appIdx},
		{"/missing", "", "", ""},
	}

	for _, tc := range cases {
		m, ok := s.resolve(cleanURLPath(tc.url))
		if tc.wantStem == "" {
			if ok {
				t.Errorf("%s: expected miss, got %+v", tc.url, m)
			}
			continue
		}
		if !ok {
			t.Errorf("%s: expected hit, got miss", tc.url)
			continue
		}
		if m.Stem != tc.wantStem {
			t.Errorf("%s: stem=%q want %q", tc.url, m.Stem, tc.wantStem)
		}
		if m.PathInfo != tc.wantInfo {
			t.Errorf("%s: pathInfo=%q want %q", tc.url, m.PathInfo, tc.wantInfo)
		}
		if m.ScriptPath != tc.wantPath {
			t.Errorf("%s: path=%q want %q", tc.url, m.ScriptPath, tc.wantPath)
		}
	}
}

func TestToRouteStem(t *testing.T) {
	if g := toRouteStem(filepath.FromSlash("foo/bar.py"), ".py"); g != "foo/bar" {
		t.Errorf("got %q", g)
	}
	if g := toRouteStem(filepath.FromSlash("index.php"), ".php"); g != "index" {
		t.Errorf("got %q", g)
	}
	if runtime.GOOS == "windows" {
		if g := toRouteStem(filepath.FromSlash("bin/tool.exe"), ""); g != "bin/tool" {
			t.Errorf("exe stem got %q", g)
		}
	}
}

func TestIsSafePath(t *testing.T) {
	dir := t.TempDir()
	if !isSafePath(dir, filepath.Join(dir, "a.txt")) {
		t.Error("expected safe")
	}
	if isSafePath(dir, filepath.Join(dir, "..", "outside")) {
		t.Error("expected unsafe")
	}
}
