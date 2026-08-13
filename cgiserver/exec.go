package cgiserver

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func (s *Server) runCGI(w http.ResponseWriter, r *http.Request, m routeMatch) error {
	// Final allowlist: never execute outside document root (symlink-safe).
	scriptPath, err := s.containedPath(m.ScriptPath)
	if err != nil {
		return err
	}
	m.ScriptPath = scriptPath

	ext := scriptExt(m.ScriptPath)

	s.mu.RLock()
	interp, ok := s.Interpreters[ext]
	s.mu.RUnlock()
	if !ok {
		// bare / exe
		if ext == "" {
			interp = ""
			ok = true
		}
	}
	if !ok {
		return fmt.Errorf("no interpreter for %s", ext)
	}

	// Built-in engines (no child process)
	if isBuiltinInterpreter(interp) {
		switch interp {
		case builtinGoHTMLTemplate:
			return s.runGoHTMLTemplate(w, r, m)
		default:
			return fmt.Errorf("unknown builtin interpreter: %s", interp)
		}
	}

	bin := m.ScriptPath
	args := []string{}
	if interp != "" {
		bin = interp
		args = []string{m.ScriptPath}
	}

	dir := filepath.Dir(m.ScriptPath)
	env := s.cgiEnv(r, m, ext)

	// Template data for embed engines (and any script that reads EASYCGI_DATA*)
	dataFile, cleanup, err := s.writeTemplateData(r, m)
	if err != nil {
		return err
	}
	if cleanup != nil {
		defer cleanup()
	}
	if dataFile != "" {
		env = injectDataEnv(env, dataFile)
		args = appendTemplateArgs(bin, args, dataFile, m.ScriptPath)
	}

	ctx := r.Context()
	var cancel context.CancelFunc
	if s.Timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, s.Timeout)
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = s.buildProcEnv(env)
	cmd.Stdin = r.Body

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	if stderr.Len() > 0 {
		fmt.Fprintf(os.Stderr, "easycgi: [%s] %s", filepath.Base(m.ScriptPath), stderr.String())
		if !strings.HasSuffix(stderr.String(), "\n") {
			fmt.Fprintln(os.Stderr)
		}
	}

	if runErr != nil {
		if ctx.Err() == context.DeadlineExceeded {
			s.serveError(w, r, http.StatusGatewayTimeout, fmt.Sprintf("timeout after %s: %v", s.Timeout, runErr))
			return nil
		}
		// If the process printed CGI headers before failing, still try to serve them.
		if stdout.Len() > 0 && looksLikeCGIHeaders(stdout.Bytes()) {
			return writeCGIOrHTML(w, stdout.Bytes())
		}
		return fmt.Errorf("%s %v: %w", bin, args, runErr)
	}

	// Both CGI and embed use the same response path: CGI headers if present, else HTML.
	return writeCGIOrHTML(w, stdout.Bytes())
}

func (s *Server) cgiEnv(r *http.Request, m routeMatch, ext string) []string {
	user, _, _ := r.BasicAuth()
	user = strings.NewReplacer(":", "", "=", "").Replace(user)

	port := "80"
	if r.TLS != nil || forwardedHTTPS(r) {
		port = "443"
	}
	if h, p, err := net.SplitHostPort(r.Host); err == nil {
		_ = h
		port = p
	}

	remoteIP, remotePort, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remoteIP = r.RemoteAddr
		remotePort = ""
	}

	env := []string{
		"SCRIPT_FILENAME=" + m.ScriptPath,
		"SCRIPT_NAME=" + m.ScriptName,
		"PATH_INFO=" + m.PathInfo,
		"REMOTE_USER=" + user,
		"REQUEST_METHOD=" + r.Method,
		"QUERY_STRING=" + r.URL.RawQuery,
		"REQUEST_URI=" + r.URL.RequestURI(),
		"DOCUMENT_ROOT=" + s.DocumentRoot,
		"GATEWAY_INTERFACE=CGI/1.1",
		"SERVER_SOFTWARE=easycgi",
		"SERVER_PROTOCOL=HTTP/1.1",
		"SERVER_PORT=" + port,
		"REMOTE_ADDR=" + remoteIP,
		"REMOTE_HOST=" + remoteIP,
		"HTTP_HOST=" + r.Host,
		// Avoid Windows console cp1252 UnicodeEncodeError in Python CGI scripts.
		"PYTHONIOENCODING=utf-8",
		"PYTHONUTF8=1",
	}
	if remotePort != "" {
		env = append(env, "REMOTE_PORT="+remotePort)
	}
	if host, _, err := net.SplitHostPort(r.Host); err == nil {
		env = append(env, "SERVER_NAME="+host)
	} else {
		env = append(env, "SERVER_NAME="+r.Host)
	}
	if m.PathInfo != "" {
		env = append(env, "PATH_TRANSLATED="+filepath.Join(s.DocumentRoot, filepath.FromSlash(m.PathInfo)))
	}
	if r.TLS != nil || forwardedHTTPS(r) {
		env = append(env, "HTTPS=on")
	}
	switch ext {
	case ".php", ".phtml", ".php3", ".php4", ".php5", ".php7", ".php8":
		env = append(env, "REDIRECT_STATUS=200")
	}
	if r.ContentLength > 0 {
		env = append(env, fmt.Sprintf("CONTENT_LENGTH=%d", r.ContentLength))
	}
	if ct := r.Header.Get("Content-Type"); ct != "" {
		env = append(env, "CONTENT_TYPE="+ct)
	}
	for k, vals := range r.Header {
		k = headerToCGI(k)
		if k == "HTTP_PROXY" {
			continue
		}
		join := ", "
		if k == "HTTP_COOKIE" {
			join = "; "
		}
		env = append(env, k+"="+strings.Join(vals, join))
	}
	return env
}

func headerToCGI(k string) string {
	k = strings.ToUpper(k)
	k = strings.ReplaceAll(k, "-", "_")
	return "HTTP_" + k
}

func (s *Server) buildProcEnv(extra []string) []string {
	envMap := map[string]string{}
	for _, key := range s.InheritEnv {
		if v := os.Getenv(key); v != "" {
			envMap[key] = v
		}
	}
	if v := os.Getenv("PATH"); v != "" {
		envMap["PATH"] = v
	}
	for _, e := range extra {
		if i := strings.IndexByte(e, '='); i > 0 {
			envMap[e[:i]] = e[i+1:]
		}
	}
	// Windows: MSYS/Git bash is often resolved via absolute hints while coreutils
	// (mkdir, wc, tr, …) are not on the user PATH. Append those bin dirs at the
	// end so shell CGI works without shadowing native Python/Node.
	if runtime.GOOS == "windows" {
		envMap["PATH"] = appendWindowsUnixToolPath(envMap["PATH"])
	}
	out := make([]string, 0, len(envMap))
	for k, v := range envMap {
		out = append(out, k+"="+v)
	}
	return out
}

// Known locations for Unix-style tools used by .sh CGI scripts on Windows.
var windowsUnixToolDirs = []string{
	`C:\msys64\usr\bin`,
	`C:\msys64\ucrt64\bin`,
	`C:\msys64\mingw64\bin`,
	`C:\msys64\clang64\bin`,
	`C:\Program Files\Git\usr\bin`,
	`C:\Program Files\Git\mingw64\bin`,
}

func appendWindowsUnixToolPath(path string) string {
	lower := strings.ToLower(path)
	var add []string
	for _, d := range windowsUnixToolDirs {
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			continue
		}
		// Already present?
		if strings.Contains(lower, strings.ToLower(d)) {
			continue
		}
		add = append(add, d)
	}
	if len(add) == 0 {
		return path
	}
	extra := strings.Join(add, string(os.PathListSeparator))
	if path == "" {
		return extra
	}
	return path + string(os.PathListSeparator) + extra
}
