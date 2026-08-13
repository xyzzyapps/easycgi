#!/usr/bin/env python3
"""Interactive hub — shows the shared wall and links every language participant."""
import html
import os
import sys
from pathlib import Path

sys.path.insert(0, str(Path(os.environ.get("DOCUMENT_ROOT", ".")).resolve() / "lib"))
import wall as W  # noqa: E402

msgs = W.read_messages(12)
visits = W.read_visits()
W.bump_visit("hub")

rows = ""
for m in msgs:
    rows += (
        f"<tr><td><span class='pill'>{html.escape(str(m.get('from','')))}</span></td>"
        f"<td>{html.escape(str(m.get('text','')))}</td>"
        f"<td class='muted'><code>{html.escape(str(m.get('path') or ''))}</code></td>"
        f"<td class='muted'>{html.escape(str(m.get('ts','')))}</td></tr>\n"
    )
if not rows:
    rows = "<tr><td colspan='4' class='muted'>Wall is empty — visit a language link to post.</td></tr>"

vrows = "".join(
    f"<tr><th>{html.escape(k)}</th><td>{v}</td></tr>"
    for k, v in sorted(visits.items(), key=lambda kv: (-kv[1], kv[0]))
) or "<tr><td colspan='2' class='muted'>No visits yet</td></tr>"

print("Content-Type: text/html; charset=utf-8")
print()
print(f"""<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>easycgi living demo</title>
  <link rel="stylesheet" href="/assets/style.css">
</head>
<body>
  <p class="pill">shared wall · multi-language</p>
  <h1>They all talk to each other</h1>
  <p class="muted">
    Every language sample <strong>reads and writes</strong> the same log
    <code>data/wall.jsonl</code> and visit counters in <code>data/visits.json</code>.
    Open a link, leave a trace, refresh this hub.
  </p>

  <div class="card">
    <h2 style="margin-top:0">Live wall</h2>
    <table>
      <thead><tr><th>From</th><th>Message</th><th>PATH_INFO</th><th>When (UTC)</th></tr></thead>
      <tbody>{rows}</tbody>
    </table>
    <p class="muted"><a href="/api/wall">JSON API /api/wall</a> ·
    <a href="/board">Ruby ERB board</a> ·
    <a href="/php/compose">PHP compose form</a></p>
  </div>

  <div class="card">
    <h2 style="margin-top:0">Visit counts (who showed up)</h2>
    <table><tbody>{vrows}</tbody></table>
  </div>

  <h2>Participants — each does something different</h2>
  <div class="grid">
    <a href="/py/hello/topic-alpha"><strong>Python greeter</strong><span>posts PATH_INFO topic + lists peers</span></a>
    <a href="/py/info"><strong>Python inspector</strong><span>env dump + visit bump</span></a>
    <a href="/rb/hello/from-ruby"><strong>Ruby greeter</strong><span>posts + counts wall lines</span></a>
    <a href="/board"><strong>Ruby ERB board</strong><span>pretty render of whole wall</span></a>
    <a href="/pl/hello/stats"><strong>Perl analyst</strong><span>word stats over wall</span></a>
    <a href="/php/hello/from-php"><strong>PHP greeter</strong><span>posts PHP note</span></a>
    <a href="/php/compose"><strong>PHP compose</strong><span>HTML form → wall</span></a>
    <a href="/js/hello/node"><strong>Node transformer</strong><span>posts uppercased echo of last msg</span></a>
    <a href="/sh/hello/shell"><strong>Shell watcher</strong><span>file size + line count</span></a>
    <a href="/tmpl/greet?name=Ada&amp;shout=hi"><strong>Go template</strong><span>reads wall via query bridge</span></a>
    <a href="/bin/gohello/built-with-go"><strong>Go binary</strong><span>appends + checksum</span></a>
    <a href="/bin/rusthello/built-with-rust"><strong>Rust binary</strong><span>appends + byte length</span></a>
    <a href="/bin/chello/built-with-c"><strong>C binary</strong><span>appends + visit stamp</span></a>
    <a href="/mix/card"><strong>Mix directory</strong><span>one folder, many langs</span></a>
    <a href="/upload"><strong>Upload</strong><span>file name → wall note</span></a>
    <a href="/api/echo/demo"><strong>Echo API</strong><span>JSON request mirror</span></a>
  </div>

  <p class="muted">Tip: open two tabs — post from PHP, watch the hub update.</p>
</body>
</html>""")
