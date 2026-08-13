package cgiserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"sort"
	"time"
)

func (s *Server) serveDebug(w http.ResponseWriter, r *http.Request, urlPath string) {
	switch urlPath {
	case "/_easycgi", "/_easycgi/", "/_easycgi/health":
		s.debugHealth(w, r)
	case "/_easycgi/routes":
		s.debugRoutes(w, r)
	default:
		s.serveError(w, r, http.StatusNotFound, "unknown debug endpoint")
	}
}

func (s *Server) debugHealth(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	n := len(s.Scripts)
	nInterp := len(s.Interpreters)
	s.mu.RUnlock()

	info := map[string]interface{}{
		"status":       "ok",
		"debug":        s.Debug,
		"documentRoot": s.DocumentRoot,
		"routes":       n,
		"interpreters": nInterp,
		"timeout":      s.Timeout.String(),
		"maxBodyBytes": s.MaxBodyBytes,
		"trustProxy":   s.TrustProxy,
		"go":           runtime.Version(),
		"time":         time.Now().UTC().Format(time.RFC3339),
	}
	writeJSON(w, info)
}

func (s *Server) debugRoutes(w http.ResponseWriter, r *http.Request) {
	routes := s.Routes()
	stems := make([]string, 0, len(routes))
	for stem := range routes {
		stems = append(stems, stem)
	}
	sort.Strings(stems)
	list := make([]map[string]string, 0, len(stems))
	for _, stem := range stems {
		list = append(list, map[string]string{
			"route":  "/" + stem,
			"script": routes[stem],
		})
	}
	writeJSON(w, map[string]interface{}{
		"count":  len(list),
		"routes": list,
	})
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(w, `{"error":%q}`, err.Error())
	}
}
