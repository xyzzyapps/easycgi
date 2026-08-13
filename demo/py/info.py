#!/usr/bin/env python3
"""Inspector — dumps CGI env and records a visit (no wall spam)."""
import html
import os
import sys
from pathlib import Path

sys.path.insert(0, str(Path(os.environ.get("DOCUMENT_ROOT", ".")).resolve() / "lib"))
import wall as W  # noqa: E402

W.bump_visit("python-info")
keys = sorted(
    k
    for k in os.environ
    if k.startswith(
        ("REQUEST_", "SCRIPT_", "PATH_", "QUERY_", "CONTENT_", "REMOTE_", "SERVER_", "HTTP_", "DOCUMENT_", "EASYCGI_")
    )
)
print("Content-Type: text/html; charset=utf-8")
print()
print("""<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Inspector</title>
<link rel="stylesheet" href="/assets/style.css"></head><body>
<p class="pill">python · inspector</p>
<h1>CGI environment</h1>
<p class="muted">Bumped <code>python-info</code> visit counter only — wall unchanged.
<a href="/">Hub</a> shows totals.</p>
<table>""")
for k in keys:
    v = os.environ.get(k, "")
    if len(v) > 180:
        v = v[:180] + "…"
    print(f"<tr><th>{html.escape(k)}</th><td><code>{html.escape(v)}</code></td></tr>")
print("</table><p><a href='/api/wall'>wall JSON</a> · <a href='/'>hub</a></p></body></html>")
