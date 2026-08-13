package cgiserver

import (
	"os"
	"runtime"
	"testing"
)

func osStat(p string) (os.FileInfo, error) { return os.Stat(p) }

func TestResolveBinaryFindsMSYSPerl(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip()
	}
	p := resolveBinary([]string{"perl"})
	if p == "" {
		t.Skip("perl not installed in known locations")
	}
	t.Logf("perl → %s", p)
	if isWSLBash(p) {
		t.Fatal("perl should not be wsl bash")
	}
}

func TestResolveBinaryPrefersMSYSBashOverWSL(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip()
	}
	p := resolveBinary([]string{"bash", "sh"})
	if p == "" {
		t.Skip("no bash")
	}
	t.Logf("bash → %s", p)
	if isWSLBash(p) {
		// only fail if msys exists
		if st, err := osStat(`C:\msys64\usr\bin\bash.exe`); err == nil && !st.IsDir() {
			t.Fatalf("should prefer msys bash, got %s", p)
		}
	}
}

func TestExpandBinCandidates(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip()
	}
	out := expandBinCandidates([]string{"perl", "bash"})
	if len(out) < 2 {
		t.Fatalf("%v", out)
	}
	// absolute hints should appear before bare names
	foundAbs := false
	for _, c := range out {
		if len(c) > 2 && c[1] == ':' {
			foundAbs = true
			break
		}
		if c == "perl" {
			break
		}
	}
	if !foundAbs {
		t.Fatalf("expected absolute hint before PATH name: %v", out)
	}
}

func TestResolveBinaryPrefersNativeNodeOverMSYS(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip()
	}
	official := `C:\Program Files\nodejs\node.exe`
	if st, err := osStat(official); err != nil || st.IsDir() {
		t.Skip("official node not installed")
	}
	// Even with MSYS first on PATH, should pick Program Files / non-MSYS node.
	old := os.Getenv("PATH")
	t.Cleanup(func() { _ = os.Setenv("PATH", old) })
	_ = os.Setenv("PATH", `C:\msys64\ucrt64\bin;C:\msys64\usr\bin;`+old)
	p := resolveBinary([]string{"node"})
	if p == "" {
		t.Fatal("node not resolved")
	}
	t.Logf("node → %s", p)
	if isMSYSPath(p) {
		t.Fatalf("expected native node, got MSYS path %s", p)
	}
}
