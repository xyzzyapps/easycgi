package cgiserver

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
)

// writeCGIOrHTML writes CGI-formatted output, or treats bare body as HTML.
func writeCGIOrHTML(w http.ResponseWriter, out []byte) error {
	if len(bytes.TrimSpace(out)) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	if !looksLikeCGIHeaders(out) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, err := w.Write(out)
		return err
	}
	return writeCGIResponse(w, out)
}

func looksLikeCGIHeaders(out []byte) bool {
	line := out
	if i := bytes.IndexAny(out, "\r\n"); i >= 0 {
		line = out[:i]
	}
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return false
	}
	if bytes.HasPrefix(line, []byte("HTTP/")) {
		return true
	}
	colon := bytes.IndexByte(line, ':')
	if colon <= 0 {
		return false
	}
	if colon+1 < len(line) && line[colon+1] == '/' {
		return false
	}
	name := string(line[:colon])
	for _, c := range name {
		if !(c == '-' || c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	if line[0] == '<' {
		return false
	}
	return true
}

func writeCGIResponse(w http.ResponseWriter, out []byte) error {
	var headerBlock, body []byte
	if i := bytes.Index(out, []byte("\r\n\r\n")); i >= 0 {
		headerBlock = out[:i]
		body = out[i+4:]
	} else if i := bytes.Index(out, []byte("\n\n")); i >= 0 {
		headerBlock = out[:i]
		body = out[i+2:]
	} else {
		headerBlock = out
		body = nil
	}

	headerReader := make([]byte, len(headerBlock), len(headerBlock)+4)
	copy(headerReader, headerBlock)
	headerReader = append(headerReader, "\r\n\r\n"...)
	br := bufio.NewReader(bytes.NewReader(headerReader))
	tp := textproto.NewReader(br)
	mimeHeader, err := tp.ReadMIMEHeader()
	if err != nil && err != io.EOF {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, werr := w.Write(out)
		return werr
	}

	status := http.StatusOK
	if s := mimeHeader.Get("Status"); s != "" {
		mimeHeader.Del("Status")
		fields := strings.Fields(s)
		if len(fields) > 0 {
			if code, err := strconv.Atoi(fields[0]); err == nil {
				status = code
			}
		}
	}
	for k, vals := range mimeHeader {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	w.WriteHeader(status)
	_, err = w.Write(body)
	return err
}
