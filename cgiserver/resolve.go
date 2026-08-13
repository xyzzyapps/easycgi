package cgiserver

import (
	"strings"
)

// routeMatch is the result of resolving a URL to a script or binary.
type routeMatch struct {
	ScriptPath string // absolute path to script/binary
	Stem       string // route stem, e.g. "foo/bar" or "foo"
	PathInfo   string // remainder, e.g. "/baz"
	ScriptName string // CGI SCRIPT_NAME, e.g. "/foo"
}

// resolve maps a cleaned URL path to a script using longest-stem match.
//
// Works for any indexed file: .py, .php, .sh, bare binaries, .exe, etc.
//
//	/foo/bar/baz + foo.py|foo.exe|foo (binary)|foo.sh → PATH_INFO=/bar/baz
//	/foo/bar/baz + foo/bar.py → PATH_INFO=/baz
func (s *Server) resolve(urlPath string) (routeMatch, bool) {
	trimmed := strings.Trim(urlPath, "/")
	var segments []string
	if trimmed != "" {
		segments = strings.Split(trimmed, "/")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	// 1) Longest exact script/binary stem
	for i := len(segments); i >= 1; i-- {
		stem := strings.Join(segments[:i], "/")
		script, ok := s.Scripts[stem]
		if !ok {
			continue
		}
		info := ""
		if i < len(segments) {
			info = "/" + strings.Join(segments[i:], "/")
		}
		return makeMatch(stem, script, info), true
	}

	// 2) Directory indexes for full path only
	for i := len(segments); i >= 0; i-- {
		if i != len(segments) {
			continue
		}
		var dir string
		if i > 0 {
			dir = strings.Join(segments[:i], "/")
		}
		for _, idx := range indexNames {
			stem := idx
			if dir != "" {
				stem = dir + "/" + idx
			}
			if script, ok := s.Scripts[stem]; ok {
				return makeMatch(stem, script, ""), true
			}
		}
	}

	return routeMatch{}, false
}

func makeMatch(stem, script, pathInfo string) routeMatch {
	scriptName := "/" + stem
	if stem == "" {
		scriptName = "/"
	}
	return routeMatch{
		ScriptPath: script,
		Stem:       stem,
		PathInfo:   pathInfo,
		ScriptName: scriptName,
	}
}
