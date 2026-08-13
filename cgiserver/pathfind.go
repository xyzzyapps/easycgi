package cgiserver

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// windowsHints maps bare tool names to common absolute install locations.
// Checked before PATH so MSYS/Git tools work when not on the user PATH,
// without prepending MSYS in front of Windows Python/Node.
var windowsHints = map[string][]string{
	"perl": {
		`C:\msys64\usr\bin\perl.exe`,
		`C:\Strawberry\perl\bin\perl.exe`,
		`C:\Perl64\bin\perl.exe`,
		`C:\Program Files\Git\usr\bin\perl.exe`,
	},
	"bash": {
		`C:\msys64\usr\bin\bash.exe`,
		`C:\Program Files\Git\usr\bin\bash.exe`,
	},
	"sh": {
		`C:\msys64\usr\bin\sh.exe`,
		`C:\Program Files\Git\usr\bin\sh.exe`,
	},
	"php-cgi": {
		`C:\php\php-cgi.exe`,
		`C:\php\php-cgi-ts.exe`,
		`C:\xampp\php\php-cgi.exe`,
	},
	"php": {
		`C:\php\php.exe`,
		`C:\xampp\php\php.exe`,
	},
	"ruby": {
		`C:\Ruby34-x64\bin\ruby.exe`,
		`C:\Ruby33-x64\bin\ruby.exe`,
		`C:\Ruby32-x64\bin\ruby.exe`,
		`C:\Ruby40-x64\bin\ruby.exe`,
	},
	"erb": {
		`C:\Ruby34-x64\bin\erb.bat`,
		`C:\Ruby33-x64\bin\erb.bat`,
		`C:\Ruby40-x64\bin\erb.bat`,
		`C:\Ruby40-x64\bin\erb`,
	},
	"python3": {
		`C:\Python314\python.exe`,
		`C:\Python313\python.exe`,
		`C:\Python312\python.exe`,
		`C:\Python311\python.exe`,
	},
	"python": {
		`C:\Python314\python.exe`,
		`C:\Python313\python.exe`,
		`C:\Python312\python.exe`,
		`C:\Python311\python.exe`,
	},
	// Prefer official Node over MSYS/MinGW copies (often missing DLLs outside mintty).
	"node": {
		`C:\Program Files\nodejs\node.exe`,
		`C:\Program Files (x86)\nodejs\node.exe`,
	},
	"lua": {
		`C:\Program Files (x86)\Lua\5.1\lua.exe`,
		`C:\Lua\5.1\lua.exe`,
	},
}

func expandBinCandidates(bins []string) []string {
	if runtime.GOOS != "windows" || len(bins) == 0 {
		return bins
	}
	seen := map[string]bool{}
	var out []string
	add := func(c string) {
		if c == "" || seen[c] {
			return
		}
		seen[c] = true
		out = append(out, c)
	}
	// Absolute hints for each bare name first
	for _, b := range bins {
		if isBuiltinInterpreter(b) || filepath.IsAbs(b) {
			continue
		}
		base := strings.TrimSuffix(strings.ToLower(b), ".exe")
		base = strings.TrimSuffix(base, ".bat")
		for _, h := range windowsHints[base] {
			add(h)
		}
	}
	// Then original candidates (PATH names + any abs already in list)
	for _, b := range bins {
		add(b)
	}
	return out
}

// resolveBinary finds an executable: absolute path, Windows hints, then PATH.
// Skips WSL System32\bash.exe and (for node/python) MSYS copies unless no alternative.
func resolveBinary(candidates []string) string {
	candidates = expandBinCandidates(candidates)
	var wslFallback, msysFallback string
	for _, c := range candidates {
		if isBuiltinInterpreter(c) {
			return c
		}
		if filepath.IsAbs(c) {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				if runtime.GOOS == "windows" && preferNativeTool(c) && isMSYSPath(c) {
					if msysFallback == "" {
						msysFallback = c
					}
					continue
				}
				return c
			}
			continue
		}
		// Walk PATH so we can skip a broken first hit (e.g. MSYS node before Program Files).
		for _, p := range lookPathAll(c) {
			if runtime.GOOS == "windows" && isWSLBash(p) {
				if wslFallback == "" {
					wslFallback = p
				}
				continue
			}
			if runtime.GOOS == "windows" && preferNativeTool(c) && isMSYSPath(p) {
				if msysFallback == "" {
					msysFallback = p
				}
				continue
			}
			return p
		}
	}
	if msysFallback != "" {
		return msysFallback
	}
	return wslFallback
}

func preferNativeTool(name string) bool {
	base := strings.ToLower(filepath.Base(name))
	base = strings.TrimSuffix(base, ".exe")
	base = strings.TrimSuffix(base, ".bat")
	base = strings.TrimSuffix(base, ".cmd")
	switch base {
	case "node", "python", "python3", "npm", "npx":
		return true
	default:
		return false
	}
}

func isMSYSPath(p string) bool {
	lp := strings.ToLower(filepath.Clean(p))
	return strings.Contains(lp, `\msys64\`) || strings.Contains(lp, `/msys64/`) ||
		strings.Contains(lp, `\mingw64\`) || strings.Contains(lp, `\ucrt64\`) ||
		strings.Contains(lp, `\clang64\`)
}

func isWSLBash(p string) bool {
	lp := strings.ToLower(filepath.Clean(p))
	return strings.Contains(lp, `\system32\bash.exe`) || strings.Contains(lp, `/system32/bash.exe`)
}

// lookPathAll returns every PATH hit for name (absolute paths), not just the first.
func lookPathAll(name string) []string {
	if filepath.IsAbs(name) {
		if st, err := os.Stat(name); err == nil && !st.IsDir() {
			return []string{name}
		}
		return nil
	}
	var out []string
	seen := map[string]bool{}
	// Current directory first on Windows when no path separators — skip; use PATH only.
	pathEnv := os.Getenv("PATH")
	exts := []string{""}
	if runtime.GOOS == "windows" {
		pathext := os.Getenv("PATHEXT")
		if pathext == "" {
			pathext = ".COM;.EXE;.BAT;.CMD"
		}
		for _, e := range strings.Split(pathext, ";") {
			e = strings.TrimSpace(e)
			if e != "" {
				exts = append(exts, e)
			}
		}
	}
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" {
			continue
		}
		for _, ext := range exts {
			// If name already has an extension matching PATHEXT, only try as-is once.
			cand := filepath.Join(dir, name+ext)
			if ext != "" && hasKnownExt(name) {
				continue
			}
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				abs := cand
				if a, err := filepath.Abs(cand); err == nil {
					abs = a
				}
				key := strings.ToLower(abs)
				if !seen[key] {
					seen[key] = true
					out = append(out, abs)
				}
			}
		}
		// Also try name as given when it already includes .exe etc.
		if hasKnownExt(name) {
			cand := filepath.Join(dir, name)
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				abs := cand
				if a, err := filepath.Abs(cand); err == nil {
					abs = a
				}
				key := strings.ToLower(abs)
				if !seen[key] {
					seen[key] = true
					out = append(out, abs)
				}
			}
		}
	}
	// Fallback to stdlib if nothing found via walk (handles weird PATH edge cases).
	if len(out) == 0 {
		if p, err := exec.LookPath(name); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func hasKnownExt(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".exe", ".bat", ".cmd", ".com":
		return true
	default:
		return false
	}
}
