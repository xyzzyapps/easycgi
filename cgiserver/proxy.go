package cgiserver

import (
	"net"
	"net/http"
	"strings"
)

// applyTrustedProxy rewrites RemoteAddr from X-Forwarded-For and notes HTTPS
// via X-Forwarded-Proto (see forwardedHTTPS).
func applyTrustedProxy(r *http.Request) {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// Left-most is the original client (common proxy convention).
		client := strings.TrimSpace(strings.Split(xff, ",")[0])
		if client != "" {
			// Preserve a port-shaped RemoteAddr for net.SplitHostPort callers.
			if _, _, err := net.SplitHostPort(client); err != nil {
				client = net.JoinHostPort(client, "0")
			}
			r.RemoteAddr = client
		}
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" && r.Header.Get("X-Forwarded-For") == "" {
		client := strings.TrimSpace(xri)
		if _, _, err := net.SplitHostPort(client); err != nil {
			client = net.JoinHostPort(client, "0")
		}
		r.RemoteAddr = client
	}
}

func forwardedHTTPS(r *http.Request) bool {
	proto := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")))
	return proto == "https"
}
