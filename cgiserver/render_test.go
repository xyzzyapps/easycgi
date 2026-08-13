package cgiserver

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLooksLikeCGIHeaders(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"Content-Type: text/html\r\n\r\n<body>", true},
		{"Status: 302\r\nLocation: /\r\n\r\n", true},
		{"<!DOCTYPE html>\n<html>", false},
		{"<h1>hi</h1>", false},
		{"hello world", false},
		{"HTTP/1.0 200 OK\r\n\r\n", true},
	}
	for _, tc := range cases {
		if g := looksLikeCGIHeaders([]byte(tc.in)); g != tc.want {
			t.Errorf("looksLikeCGIHeaders(%q)=%v want %v", tc.in, g, tc.want)
		}
	}
}

func TestWriteCGIOrHTML_BareHTML(t *testing.T) {
	rr := httptest.NewRecorder()
	body := "<h1>hello from erb</h1>"
	if err := writeCGIOrHTML(rr, []byte(body)); err != nil {
		t.Fatal(err)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("Content-Type=%q", ct)
	}
	if rr.Body.String() != body {
		t.Fatalf("body=%q", rr.Body.String())
	}
}

func TestWriteCGIOrHTML_WithHeaders(t *testing.T) {
	rr := httptest.NewRecorder()
	out := "Status: 201\r\nContent-Type: text/plain\r\n\r\ncreated"
	if err := writeCGIOrHTML(rr, []byte(out)); err != nil {
		t.Fatal(err)
	}
	if rr.Code != 201 {
		t.Fatalf("status=%d", rr.Code)
	}
	if rr.Header().Get("Content-Type") != "text/plain" {
		t.Fatalf("ct=%q", rr.Header().Get("Content-Type"))
	}
	if rr.Body.String() != "created" {
		t.Fatalf("body=%q", rr.Body.String())
	}
}

func TestExecModeForEmbedded(t *testing.T) {
	if execModeFor(".erb") != modeRender {
		t.Error(".erb should be render")
	}
	if execModeFor(".ejs") != modeRender {
		t.Error(".ejs should be render")
	}
	if execModeFor(".php") != modeCGI {
		t.Error(".php should be cgi")
	}
	if execModeFor(".phtml") != modeCGI {
		t.Error(".phtml should be cgi")
	}
	if execModeFor(".j2") != modeRender {
		t.Error(".j2 should be render")
	}
}
