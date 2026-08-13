// easycgi — zero-config multi-language CGI server.
//
// Adapted from github.com/mback2k/simple-cgi-server (GPLv3).
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mback2k/simple-cgi-server/cgiserver"
)

func main() {
	doctorMode := false
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "init":
			dir := "."
			if len(os.Args) > 2 {
				dir = os.Args[2]
			}
			if err := runInit(dir); err != nil {
				fmt.Fprintf(os.Stderr, "easycgi init: %v\n", err)
				os.Exit(1)
			}
			return
		case "doctor":
			doctorMode = true
			os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
		}
	}

	addr := flag.String("addr", envOr("EASYCGI_ADDR", cgiserver.DefaultAddr), "listen address; prefer 127.0.0.1:8080 behind a proxy (EASYCGI_ADDR)")
	root := flag.String("root", envOr("EASYCGI_ROOT", "."), "document root (EASYCGI_ROOT)")
	check := flag.Bool("check", false, "index scripts, print routes, exit")
	debug := flag.Bool("debug", false, "debug mode: full errors, auto-reindex, /_easycgi/* (EASYCGI_DEBUG=1)")
	timeout := flag.Duration("timeout", envDuration("EASYCGI_TIMEOUT", cgiserver.DefaultTimeout), "CGI process timeout; 0=none (EASYCGI_TIMEOUT)")
	maxBody := flag.Int64("max-body", envInt64("EASYCGI_MAX_BODY", cgiserver.DefaultMaxBodyBytes), "max request body bytes; 0=unlimited (EASYCGI_MAX_BODY)")
	trustProxy := flag.Bool("trust-proxy", envBool("EASYCGI_TRUST_PROXY"), "trust X-Forwarded-For / X-Forwarded-Proto (EASYCGI_TRUST_PROXY)")
	accessLog := flag.Bool("access-log", envBoolDefault("EASYCGI_ACCESS_LOG", true), "log requests to stderr (EASYCGI_ACCESS_LOG)")
	sqlite := flag.String("sqlite", envOr("EASYCGI_SQLITE", "easycgi.db"), "SQLite access log path; use off to disable (EASYCGI_SQLITE)")
	quiet := flag.Bool("quiet", envBool("EASYCGI_QUIET"), "less startup noise (EASYCGI_QUIET)")
	secHeaders := flag.Bool("security-headers", envBoolDefault("EASYCGI_SECURITY_HEADERS", true), "send nosniff/frame-deny/CSP (EASYCGI_SECURITY_HEADERS)")
	cors := flag.String("cors", envOr("EASYCGI_CORS", ""), "CORS Allow-Origin value, e.g. * or https://app.example (EASYCGI_CORS)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `easycgi — zero-config CGI + static file server

Usage:
  easycgi [flags] [document-root]
  easycgi init [dir]
  easycgi doctor [flags] [document-root]

Flags:
`)
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, `
Examples:
  easycgi -addr 127.0.0.1:8080 -trust-proxy ./app
  easycgi -sqlite easycgi.db ./app
  easycgi doctor ./app
  easycgi-dashboard -db easycgi.db -addr 127.0.0.1:9090
`)
	}
	flag.Parse()

	docRoot := *root
	if flag.NArg() > 0 {
		docRoot = flag.Arg(0)
	}

	if doctorMode {
		os.Exit(runDoctor(docRoot, *sqlite, *addr))
	}

	s := cgiserver.New()
	s.Address = *addr
	s.DocumentRoot = docRoot
	s.Debug = *debug || envBool("EASYCGI_DEBUG")
	s.Timeout = *timeout
	s.MaxBodyBytes = *maxBody
	s.TrustProxy = *trustProxy
	s.AccessLog = *accessLog
	s.SQLitePath = *sqlite
	s.Quiet = *quiet
	s.SecurityHeaders = *secHeaders
	s.CORSOrigin = *cors

	if err := s.Prepare(); err != nil {
		fmt.Fprintf(os.Stderr, "easycgi: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	if *check {
		printRoutes(s)
		os.Exit(0)
	}

	if w := bindWarning(*addr); w != "" && !*quiet {
		fmt.Fprintf(os.Stderr, "easycgi: warning: %s\n", w)
	}
	if s.Debug && !*quiet {
		if strings.HasPrefix(*addr, ":") || strings.HasPrefix(*addr, "0.0.0.0:") {
			fmt.Fprintf(os.Stderr, "easycgi: warning: -debug on a non-loopback bind exposes /_easycgi/*\n")
		}
	}

	s.LogStartup()

	srv := &http.Server{
		Addr:              s.Address,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "easycgi: %v\n", err)
			os.Exit(1)
		}
	case sig := <-sigCh:
		fmt.Fprintf(os.Stderr, "easycgi: shutting down (%v)…\n", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "easycgi: shutdown: %v\n", err)
			os.Exit(1)
		}
		_ = s.Close()
		fmt.Fprintf(os.Stderr, "easycgi: bye\n")
	}
}

func printRoutes(s *cgiserver.Server) {
	routes := s.Routes()
	stems := make([]string, 0, len(routes))
	for stem := range routes {
		stems = append(stems, stem)
	}
	sort.Strings(stems)
	for _, stem := range stems {
		fmt.Printf("/%s\n", stem)
	}
	mode := "production"
	if s.Debug {
		mode = "debug"
	}
	fmt.Fprintf(os.Stderr, "easycgi: OK — %d route(s) under %s (%s)\n", len(routes), s.DocumentRoot, mode)
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envBool(key string) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func envBoolDefault(key string, def bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	return envBool(key)
}

func envDuration(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	// allow bare seconds "30" or duration "30s"
	if d, err := time.ParseDuration(v); err == nil {
		return d
	}
	if n, err := strconv.Atoi(v); err == nil {
		return time.Duration(n) * time.Second
	}
	return def
}

func envInt64(key string, def int64) int64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return def
	}
	return n
}
