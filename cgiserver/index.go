package cgiserver

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

func (s *Server) discoverInterpreters() error {
	found := map[string]string{}
	for _, lang := range languages {
		bins := lang.Bins
		if bins == nil {
			bins = []string{}
		}
		var resolved string
		if len(bins) == 0 {
			resolved = ""
		} else if len(bins) == 1 && isBuiltinInterpreter(bins[0]) {
			resolved = bins[0]
		} else {
			resolved = resolveBinary(bins)
			if resolved == "" {
				if !s.Quiet {
					fmt.Fprintf(os.Stderr, "easycgi: note: %s (%v) not found — skipping %v\n",
						lang.Label, bins, lang.Exts)
				}
				continue
			}
		}
		mode := "cgi"
		if lang.Mode == modeRender {
			mode = "embed"
		}
		registered := []string{}
		for _, ext := range lang.Exts {
			if ext == "" {
				found[""] = ""
				registered = append(registered, "(binary)")
				continue
			}
			found[ext] = resolved
			registered = append(registered, ext)
		}
		if len(registered) == 0 {
			continue
		}
		target := "(exec file)"
		if resolved != "" {
			if isBuiltinInterpreter(resolved) {
				target = "built-in"
			} else {
				target = resolved
			}
		}
		if !s.Quiet {
			fmt.Fprintf(os.Stderr, "easycgi: %s %v → %s (%s)\n", lang.Label, registered, target, mode)
		}
	}
	found[""] = ""
	s.mu.Lock()
	s.Interpreters = found
	s.mu.Unlock()
	return nil
}

// indexScripts walks the document root (caller may hold s.mu for locked variant).
func (s *Server) indexScripts() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.indexScriptsLocked()
}

func (s *Server) indexScriptsLocked() error {
	scripts := map[string]string{}
	collisions := map[string][]string{}

	err := filepath.Walk(s.DocumentRoot, func(fpath string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			base := info.Name()
			if base != "." && strings.HasPrefix(base, ".") {
				return filepath.SkipDir
			}
			switch base {
			case "node_modules", "vendor", "__pycache__":
				return filepath.SkipDir
			}
			// Skip source trees for compiled demos (not CGI routes)
			if base == "go" || base == "rust" || base == "c" {
				// only skip if it looks like our demo layout (has main.go / main.rs / hello.c)
				// Don't skip random go/ packages that are CGI... rare. Skip build dirs by name in demo.
				// Safer: skip only known non-route dirs
			}
			return nil
		}
		if strings.HasPrefix(info.Name(), ".") {
			return nil
		}
		// Skip build artifacts
		if strings.HasSuffix(strings.ToLower(info.Name()), ".pdb") {
			return nil
		}

		origExt := strings.ToLower(filepath.Ext(fpath))
		ext := detectScriptExt(fpath)
		isWinExe := runtime.GOOS == "windows" && origExt == ".exe"

		if _, ok := s.Interpreters[ext]; !ok {
			return nil
		}

		if ext == "" {
			if runtime.GOOS == "windows" {
				if !isWinExe {
					return nil
				}
			} else if info.Mode()&0111 == 0 {
				return nil
			}
		}
		if ext == ".cgi" && runtime.GOOS != "windows" {
			if info.Mode()&0111 == 0 {
				return nil
			}
		}

		realPath, err := s.containedPath(fpath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "easycgi: skip unsafe path %s: %v\n", fpath, err)
			return nil
		}

		rel, err := filepath.Rel(s.DocumentRoot, fpath)
		if err != nil {
			return err
		}
		// Don't index compiler sources under demo/go, demo/rust, demo/c as scripts
		relSlash := filepath.ToSlash(rel)
		if strings.HasPrefix(relSlash, "go/") || strings.HasPrefix(relSlash, "rust/") ||
			strings.HasPrefix(relSlash, "c/") {
			// allow only if executable already handled; skip .go .rs .c sources
			if ext == ".go" || ext == ".rs" || ext == ".c" || ext == ".h" {
				return nil
			}
		}

		stem := toRouteStem(rel, ext)
		if stem == "" {
			return nil
		}

		collisions[stem] = append(collisions[stem], realPath)
		scripts[stem] = realPath
		return nil
	})
	if err != nil {
		return err
	}

	var conflicts []string
	for stem, files := range collisions {
		if len(files) > 1 {
			names := make([]string, len(files))
			for i, f := range files {
				rel, _ := filepath.Rel(s.DocumentRoot, f)
				names[i] = filepath.ToSlash(rel)
			}
			sort.Strings(names)
			conflicts = append(conflicts, fmt.Sprintf("  /%s  ←  %s", stem, strings.Join(names, ", ")))
		}
	}
	if len(conflicts) > 0 {
		sort.Strings(conflicts)
		return fmt.Errorf("ambiguous scripts (same route, different files) — rename or remove duplicates:\n%s",
			strings.Join(conflicts, "\n"))
	}

	s.Scripts = scripts
	return nil
}
