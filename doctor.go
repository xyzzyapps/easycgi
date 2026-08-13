package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/mback2k/simple-cgi-server/cgiserver"
)

func runDoctor(docRoot string, sqlitePath string, addr string) int {
	fmt.Println("easycgi doctor")
	fmt.Println(strings.Repeat("─", 48))
	fmt.Printf("go:           %s %s/%s\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)
	fmt.Printf("time:         %s\n", time.Now().Format(time.RFC3339))
	fmt.Printf("document:     %s\n", docRoot)
	fmt.Printf("listen:       %s\n", addr)
	if warn := bindWarning(addr); warn != "" {
		fmt.Printf("bind warning: %s\n", warn)
	}

	abs, err := filepath.Abs(docRoot)
	if err != nil {
		fmt.Printf("FAIL document root: %v\n", err)
		return 1
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		fmt.Printf("FAIL document root not a directory: %s\n", abs)
		return 1
	}
	fmt.Printf("document abs: %s  OK\n", abs)
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		fmt.Printf("realpath:     %s\n", real)
	}

	// Interpreters
	fmt.Println()
	fmt.Println("Interpreters on PATH:")
	candidates := []struct{ name string; bins []string }{
		{"Python", []string{"python3", "python"}},
		{"PHP CGI", []string{"php-cgi", "php"}},
		{"Perl", []string{"perl"}},
		{"Ruby", []string{"ruby"}},
		{"Node", []string{"node"}},
		{"Bash", []string{"bash", "sh"}},
		{"ERB", []string{"erb"}},
	}
	foundAny := false
	for _, c := range candidates {
		var hit string
		for _, b := range c.bins {
			if p, err := exec.LookPath(b); err == nil {
				hit = p
				break
			}
		}
		if hit != "" {
			foundAny = true
			fmt.Printf("  OK  %-10s %s\n", c.name, hit)
		} else {
			fmt.Printf("  --  %-10s (not found: %v)\n", c.name, c.bins)
		}
	}
	if !foundAny {
		fmt.Println("WARN no common interpreters found — only static files / binaries will work")
	}

	// Index
	fmt.Println()
	s := cgiserver.New()
	s.DocumentRoot = abs
	s.SQLitePath = ""
	s.Quiet = true
	s.AccessLog = false
	if err := s.Prepare(); err != nil {
		fmt.Printf("FAIL prepare/index: %v\n", err)
		return 1
	}
	routes := s.Routes()
	fmt.Printf("Routes indexed: %d\n", len(routes))
	stems := make([]string, 0, len(routes))
	for k := range routes {
		stems = append(stems, k)
	}
	sort.Strings(stems)
	limit := 20
	for i, stem := range stems {
		if i >= limit {
			fmt.Printf("  … and %d more (use easycgi -check)\n", len(stems)-limit)
			break
		}
		rel, _ := filepath.Rel(abs, routes[stem])
		fmt.Printf("  /%s  →  %s\n", stem, filepath.ToSlash(rel))
	}

	// SQLite
	fmt.Println()
	sp := cgiserver.NormalizeSQLitePath(sqlitePath)
	if sp == "" {
		fmt.Println("SQLite:       disabled")
	} else {
		fmt.Printf("SQLite path:  %s\n", sp)
		dir := filepath.Dir(sp)
		if dir == "." {
			dir, _ = os.Getwd()
		}
		if tw, err := os.Stat(dir); err != nil || !tw.IsDir() {
			fmt.Printf("WARN sqlite dir missing: %s\n", dir)
		} else {
			// try create/write
			f, err := os.CreateTemp(dir, ".easycgi-doctor-*")
			if err != nil {
				fmt.Printf("FAIL sqlite dir not writable: %v\n", err)
				return 1
			}
			name := f.Name()
			f.Close()
			os.Remove(name)
			fmt.Println("SQLite dir:   writable OK")
		}
	}

	// Port probe
	fmt.Println()
	host, port := splitAddr(addr)
	if port != "" {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, port))
		if err != nil {
			fmt.Printf("WARN cannot bind %s: %v (already in use?)\n", addr, err)
		} else {
			ln.Close()
			fmt.Printf("Bind %s:     OK\n", addr)
		}
	}

	fmt.Println()
	fmt.Println("doctor: OK")
	return 0
}

func bindWarning(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "address starts with ':' — listens on all interfaces; prefer 127.0.0.1:8080 behind a reverse proxy"
	}
	if strings.HasPrefix(addr, "0.0.0.0:") {
		return "0.0.0.0 binds all interfaces; prefer 127.0.0.1 if only the proxy should connect"
	}
	return ""
}

func splitAddr(addr string) (host, port string) {
	if strings.HasPrefix(addr, ":") {
		return "127.0.0.1", strings.TrimPrefix(addr, ":")
	}
	h, p, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, ""
	}
	return h, p
}
