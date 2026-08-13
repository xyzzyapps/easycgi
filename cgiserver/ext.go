package cgiserver

import (
	"path/filepath"
	"runtime"
	"strings"
)

// Compound extensions checked before filepath.Ext (longest first).
var compoundExts = []string{
	".blade.php",
	".html.twig",
	".xml.twig",
	".js.twig",
	".css.twig",
}

// detectScriptExt returns the catalog key for a filesystem path.
func detectScriptExt(fpath string) string {
	lower := strings.ToLower(filepath.ToSlash(fpath))
	for _, c := range compoundExts {
		if strings.HasSuffix(lower, c) {
			return c
		}
	}
	ext := strings.ToLower(filepath.Ext(fpath))
	if runtime.GOOS == "windows" && ext == ".exe" {
		return ""
	}
	return ext
}

// toRouteStem converts relative path + ext → route stem without extension.
func toRouteStem(rel, ext string) string {
	rel = filepath.ToSlash(rel)
	if ext != "" {
		lower := strings.ToLower(rel)
		if strings.HasSuffix(lower, ext) {
			rel = rel[:len(rel)-len(ext)]
		}
	} else if runtime.GOOS == "windows" {
		if strings.HasSuffix(strings.ToLower(rel), ".exe") {
			rel = rel[:len(rel)-4]
		}
	}
	return strings.TrimPrefix(rel, "/")
}

func scriptExt(path string) string {
	return detectScriptExt(path)
}
