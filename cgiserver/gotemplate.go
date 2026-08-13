package cgiserver

import (
	"bytes"
	"fmt"
	htmltemplate "html/template"
	"net/http"
	"os"
	"path/filepath"
)

// runGoHTMLTemplate renders a file with Go's html/template (built-in, no CLI).
//
// Data available in templates:
//
//	{{.Params.name}} or {{.name}}     — query params (first value)
//	{{.Query.name}}                   — []string query values
//	{{.PATH_INFO}} {{.PathInfo}}
//	{{.SCRIPT_NAME}} {{.ScriptName}}
//	{{.REQUEST_METHOD}} {{.Method}}
//	{{.QUERY_STRING}} {{.QueryString}}
//	{{.Path}}                         — request URL path
func (s *Server) runGoHTMLTemplate(w http.ResponseWriter, r *http.Request, m routeMatch) error {
	name := filepath.Base(m.ScriptPath)
	tmpl, err := htmltemplate.New(name).
		Option("missingkey=zero").
		ParseFiles(m.ScriptPath)
	if err != nil {
		return fmt.Errorf("go html/template parse %s: %w", m.ScriptPath, err)
	}

	data := buildGoTemplateData(r, m)
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return fmt.Errorf("go html/template execute %s: %w", m.ScriptPath, err)
	}
	return writeCGIOrHTML(w, buf.Bytes())
}

func buildGoTemplateData(r *http.Request, m routeMatch) map[string]any {
	q := r.URL.Query()
	params := make(map[string]string, len(q))
	for k, vs := range q {
		if len(vs) > 0 {
			params[k] = vs[0]
		}
	}
	data := map[string]any{
		"Params":         params,
		"Query":          q,
		"Path":           r.URL.Path,
		"PathInfo":       m.PathInfo,
		"PATH_INFO":      m.PathInfo,
		"ScriptName":     m.ScriptName,
		"SCRIPT_NAME":    m.ScriptName,
		"Method":         r.Method,
		"REQUEST_METHOD": r.Method,
		"QueryString":    r.URL.RawQuery,
		"QUERY_STRING":   r.URL.RawQuery,
		"Host":           r.Host,
		"RemoteAddr":     r.RemoteAddr,
	}
	// Flatten query params for {{.title}} style templates
	for k, v := range params {
		if _, exists := data[k]; !exists {
			data[k] = v
		}
	}
	// Common env passthrough for templates that expect CGI names
	for _, key := range []string{"DOCUMENT_ROOT", "SERVER_NAME", "HTTP_HOST"} {
		if v := os.Getenv(key); v != "" {
			data[key] = v
		}
	}
	return data
}
