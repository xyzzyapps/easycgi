// Go binary participant — appends to data/wall.jsonl and prints a simple checksum.
package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func main() {
	root := os.Getenv("DOCUMENT_ROOT")
	if root == "" {
		root, _ = os.Getwd()
	}
	data := filepath.Join(root, "data")
	_ = os.MkdirAll(data, 0o755)
	wall := filepath.Join(data, "wall.jsonl")
	pi := os.Getenv("PATH_INFO")

	body, _ := os.ReadFile(wall)
	sum := sha1.Sum(body)
	msg := map[string]any{
		"ts":   time.Now().UTC().Format(time.RFC3339),
		"from": "go-bin",
		"text": fmt.Sprintf("Go binary saw %d wall bytes, sha1=%s", len(body), hex.EncodeToString(sum[:6])),
		"path": pi,
		"role": "checksum",
	}
	b, _ := json.Marshal(msg)
	f, err := os.OpenFile(wall, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		f.Write(append(b, '\n'))
		f.Close()
	}
	bump(filepath.Join(data, "visits.json"), "go-bin")

	fmt.Print("Content-Type: text/html; charset=utf-8\r\n\r\n")
	fmt.Printf(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>Go binary</title>
<link rel="stylesheet" href="/assets/style.css"></head><body>
<p class="pill">go binary · checksum</p>
<h1>Go measured the wall</h1>
<div class="card"><pre>%s</pre>
<p class="muted">PATH_INFO=<code>%s</code></p></div>
<p>Others can react:
<a href="/js/hello/after-go">Node riff</a> ·
<a href="/pl/hello">Perl stats</a> ·
<a href="/board">ERB board</a> ·
<a href="/">hub</a></p>
</body></html>`, htmlEscape(msg["text"].(string)), htmlEscape(pi))
}

func bump(path, key string) {
	visits := map[string]int{}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &visits)
	}
	visits[key]++
	b, _ := json.MarshalIndent(visits, "", "  ")
	_ = os.WriteFile(path, b, 0o644)
}

func htmlEscape(s string) string {
	r := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			r = append(r, "&amp;"...)
		case '<':
			r = append(r, "&lt;"...)
		case '>':
			r = append(r, "&gt;"...)
		default:
			r = append(r, s[i])
		}
	}
	return string(r)
}
