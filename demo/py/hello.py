#!/usr/bin/env python3
"""Greeter — posts a topic from PATH_INFO and shows recent wall + who visited."""
import html
import os
import sys
from pathlib import Path

sys.path.insert(0, str(Path(os.environ.get("DOCUMENT_ROOT", ".")).resolve() / "lib"))
import wall as W  # noqa: E402

topic = (os.environ.get("PATH_INFO") or "/general").strip("/") or "general"
msg = W.append_message(
    "python",
    f"Python checked in on topic «{topic}»",
    {"role": "greeter"},
)
others = [m for m in W.read_messages(8) if m.get("from") != "python"][:5]
visits = W.read_visits()

peer_html = "".join(
    f"<li><strong>{html.escape(str(m.get('from')))}</strong>: "
    f"{html.escape(str(m.get('text','')))[:80]}</li>"
    for m in others
) or "<li class='muted'>No other languages yet — try Ruby or PHP.</li>"

print("Content-Type: text/html; charset=utf-8")
print()
print(f"""<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>Python greeter</title>
<link rel="stylesheet" href="/assets/style.css"></head><body>
<p class="pill">python · greeter</p>
<h1>Topic: {html.escape(topic)}</h1>
<div class="card">
  <p>I just wrote to the shared wall:</p>
  <pre>{html.escape(msg['text'])}</pre>
</div>
<div class="card">
  <h2 style="margin-top:0">What others said recently</h2>
  <ul>{peer_html}</ul>
  <p class="muted">Visits — python={visits.get('python',0)},
  ruby={visits.get('ruby',0)}, php={visits.get('php',0)},
  node={visits.get('node',0)}</p>
</div>
<p>
  <a href="/py/hello/another-topic">another topic</a> ·
  <a href="/board">see ERB board</a> ·
  <a href="/php/compose">compose in PHP</a> ·
  <a href="/">hub</a>
</p>
</body></html>""")
