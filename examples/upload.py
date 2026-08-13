#!/usr/bin/env python3
"""
Multipart file upload example (stdlib only, no cgi module — works on Python 3.13+).

  GET  /upload  → HTML form
  POST /upload  → show uploaded filename + size
"""
import os
import sys
from html import escape


def headers_html():
    print("Content-Type: text/html; charset=utf-8")
    print()


def form_page():
    headers_html()
    print("""<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Upload</title>
  <link rel="stylesheet" href="/assets/style.css">
</head>
<body>
  <h1>Multipart upload</h1>
  <form method="POST" action="/upload" enctype="multipart/form-data">
    <p><label>Note <input name="note" placeholder="optional note"></label></p>
    <p><label>File <input type="file" name="file" required></label></p>
    <p><button type="submit">Upload</button></p>
  </form>
  <p><a href="/">Home</a></p>
</body>
</html>""")


def parse_multipart(body: bytes, content_type: str):
    """Very small multipart parser for demos (not a full RFC implementation)."""
    fields = {}
    files = {}
    if "boundary=" not in content_type:
        return fields, files
    boundary = content_type.split("boundary=", 1)[1].strip().strip('"').encode()
    parts = body.split(b"--" + boundary)
    for part in parts:
        if not part or part in (b"--\r\n", b"--", b"\r\n"):
            continue
        if part.startswith(b"--"):
            continue
        if part.startswith(b"\r\n"):
            part = part[2:]
        if part.endswith(b"\r\n"):
            part = part[:-2]
        if b"\r\n\r\n" not in part:
            continue
        head, data = part.split(b"\r\n\r\n", 1)
        if data.endswith(b"\r\n"):
            data = data[:-2]
        headers = head.decode("utf-8", "replace").split("\r\n")
        disp = ""
        for h in headers:
            if h.lower().startswith("content-disposition:"):
                disp = h.split(":", 1)[1].strip()
        name = None
        filename = None
        for bit in disp.split(";"):
            bit = bit.strip()
            if bit.startswith("name="):
                name = bit.split("=", 1)[1].strip().strip('"')
            elif bit.startswith("filename="):
                filename = bit.split("=", 1)[1].strip().strip('"')
        if not name:
            continue
        if filename is not None:
            files[name] = {"filename": filename, "data": data}
        else:
            fields[name] = data.decode("utf-8", "replace")
    return fields, files


def main():
    method = os.environ.get("REQUEST_METHOD", "GET").upper()
    if method == "GET":
        form_page()
        return

    length = int(os.environ.get("CONTENT_LENGTH") or 0)
    body = sys.stdin.buffer.read(length) if length else b""
    ctype = os.environ.get("CONTENT_TYPE", "")
    fields, files = parse_multipart(body, ctype)

    headers_html()
    print("<!DOCTYPE html><html><body>")
    print("<h1>Upload result</h1>")
    f = files.get("file")
    if not f or not f.get("filename"):
        print("<p>No file received.</p>")
    else:
        name = os.path.basename(f["filename"])
        data = f["data"]
        print(f"<p>Received <strong>{escape(name)}</strong> ({len(data)} bytes).</p>")
        note = fields.get("note", "")
        if note:
            print(f"<p>Note: {escape(note)}</p>")
        print("<p>First 64 bytes (repr):</p><pre>")
        print(escape(repr(data[:64])))
        print("</pre>")
    print('<p><a href="/upload">Again</a> · <a href="/">Home</a></p>')
    print("</body></html>")


if __name__ == "__main__":
    main()
