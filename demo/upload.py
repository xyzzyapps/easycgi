#!/usr/bin/env python3
"""Upload — filename becomes a wall note so other languages can see it."""
import html
import os
import sys
from pathlib import Path

sys.path.insert(0, str(Path(os.environ.get("DOCUMENT_ROOT", ".")).resolve() / "lib"))
import wall as W  # noqa: E402


def out(body: str):
    print("Content-Type: text/html; charset=utf-8")
    print()
    print(body)


def parse_multipart(body: bytes, content_type: str):
    fields, files = {}, {}
    if "boundary=" not in content_type:
        return fields, files
    boundary = content_type.split("boundary=", 1)[1].strip().strip('"').encode()
    for part in body.split(b"--" + boundary):
        if not part or part.startswith(b"--"):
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
        disp = ""
        for h in head.decode("utf-8", "replace").split("\r\n"):
            if h.lower().startswith("content-disposition:"):
                disp = h.split(":", 1)[1]
        name = filename = None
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
    if os.environ.get("REQUEST_METHOD", "GET").upper() == "GET":
        out("""<!DOCTYPE html><html lang=en><head><meta charset=utf-8><title>Upload</title>
<link rel=stylesheet href=/assets/style.css></head><body>
<p class=pill>upload · feeds the wall</p>
<h1>Upload becomes a wall message</h1>
<form method=POST action=/upload enctype=multipart/form-data class=card>
<p><label>Note <input name=note></label></p>
<p><label>File <input type=file name=file required></label></p>
<p><button type=submit>Upload &amp; post to wall</button></p>
</form>
<p><a href=/board>ERB board</a> · <a href=/>hub</a></p>
</body></html>""")
        return
    n = int(os.environ.get("CONTENT_LENGTH") or 0)
    body = sys.stdin.buffer.read(n) if n else b""
    fields, files = parse_multipart(body, os.environ.get("CONTENT_TYPE", ""))
    f = files.get("file")
    if not f or not f.get("filename"):
        out("<html><body><p>No file</p><a href=/upload>Again</a></body></html>")
        return
    name = os.path.basename(f["filename"])
    size = len(f["data"])
    note = fields.get("note", "")
    text = f"Upload «{name}» ({size} bytes)" + (f" — {note}" if note else "")
    W.append_message("upload", text, {"filename": name, "bytes": size})
    out(f"""<!DOCTYPE html><html lang=en><head><meta charset=utf-8><title>Uploaded</title>
<link rel=stylesheet href=/assets/style.css></head><body>
<p class=pill>upload</p><h1>Posted to shared wall</h1>
<div class=card><pre>{html.escape(text)}</pre>
<p class=muted>Perl can count words in this; Node can uppercase it; hub shows it live.</p></div>
<p><a href=/board>ERB board</a> · <a href=/js/hello/after-upload>Node riff</a> ·
<a href=/pl/hello>Perl stats</a> · <a href=/>hub</a></p>
</body></html>""")


if __name__ == "__main__":
    main()
