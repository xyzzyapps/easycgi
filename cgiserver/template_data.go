package cgiserver

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// requestData is exposed to embed engines via EASYCGI_DATA / EASYCGI_DATA_FILE.
type requestData struct {
	Method      string              `json:"REQUEST_METHOD"`
	QueryString string              `json:"QUERY_STRING"`
	PathInfo    string              `json:"PATH_INFO"`
	ScriptName  string              `json:"SCRIPT_NAME"`
	Path        string              `json:"path"`
	Query       map[string][]string `json:"query"`
	// Flat query: first value only (handy for mustache/jinja)
	Params map[string]string `json:"params"`
}

// writeTemplateData writes a temp JSON file with request metadata.
// Returns path, cleanup func, error. Always sets EASYCGI_DATA in env via caller.
func (s *Server) writeTemplateData(r *http.Request, m routeMatch) (path string, cleanup func(), err error) {
	q := r.URL.Query()
	params := make(map[string]string, len(q))
	for k, vs := range q {
		if len(vs) > 0 {
			params[k] = vs[0]
		}
	}
	data := requestData{
		Method:      r.Method,
		QueryString: r.URL.RawQuery,
		PathInfo:    m.PathInfo,
		ScriptName:  m.ScriptName,
		Path:        r.URL.Path,
		Query:       q,
		Params:      params,
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return "", nil, err
	}

	// Also expose inline JSON in env (small payloads).
	// Large bodies are not included — only query/path metadata.
	_ = raw

	f, err := os.CreateTemp("", "easycgi-data-*.json")
	if err != nil {
		return "", nil, err
	}
	path = f.Name()
	if _, err := f.Write(raw); err != nil {
		f.Close()
		os.Remove(path)
		return "", nil, err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return "", nil, err
	}

	// Stash JSON in env through a side channel: return path; caller adds
	// EASYCGI_DATA_FILE and we also need EASYCGI_DATA — do both in runCGI via
	// reading the file content into env (size-limited).
	if len(raw) < 32*1024 {
		// Caller will re-read; set via extra return? Simpler: store on path only
		// and set both in runCGI after write.
	}

	cleanup = func() { _ = os.Remove(path) }
	return path, cleanup, nil
}

// after writeTemplateData, inject env — handled in runCGI:

func injectDataEnv(env []string, dataFile string) []string {
	if dataFile == "" {
		return env
	}
	env = append(env, "EASYCGI_DATA_FILE="+dataFile)
	if b, err := os.ReadFile(dataFile); err == nil && len(b) < 32*1024 {
		env = append(env, "EASYCGI_DATA="+string(b))
	}
	return env
}

// appendTemplateArgs adds CLI flags for engines that take a data file.
// args currently is [scriptPath] or similar.
func appendTemplateArgs(bin string, args []string, dataFile, scriptPath string) []string {
	base := strings.ToLower(filepath.Base(bin))
	// strip .exe
	base = strings.TrimSuffix(base, ".exe")
	base = strings.TrimSuffix(base, ".bat")
	base = strings.TrimSuffix(base, ".cmd")

	switch {
	case strings.Contains(base, "minijinja"):
		return args
	case strings.Contains(base, "jinja2") || base == "j2" || strings.Contains(base, "jinja"):
		return args
	case strings.Contains(base, "mustache"):
		// mustache(1): mustache view.json template.mustache
		return []string{dataFile, scriptPath}
	case strings.Contains(base, "twig"):
		// most CLIs: twig template.twig  (data via env / stdin varies)
		return args
	case strings.Contains(base, "blade"):
		return args
	default:
		return args
	}
}
