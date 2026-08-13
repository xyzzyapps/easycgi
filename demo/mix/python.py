#!/usr/bin/env python3
"""mix/python — reverse-chronological last 3 messages (digest role)."""
import html, os, sys
from pathlib import Path
sys.path.insert(0, str(Path(os.environ.get("DOCUMENT_ROOT", ".")).resolve() / "lib"))
import wall as W
msgs_before = W.read_messages(3)
digest = " | ".join(f"{m.get('from')}:{str(m.get('text',''))[:40]}" for m in msgs_before) or "(empty)"
msg = W.append_message(
    "mix-python",
    f"mix/python digested last 3: {digest[:120]}",
    {"folder": "mix", "role": "digest"},
)
print("Content-Type: text/html; charset=utf-8")
print()
print(f"""<!DOCTYPE html><html><head><meta charset=utf-8>
<link rel=stylesheet href=/assets/style.css></head><body>
<p class=pill>mix · python · digest</p><h1>mix/python</h1>
<div class=card><p>Posted a digest of the previous 3 wall lines so others can react.</p>
<pre>{html.escape(msg['text'])}</pre></div>
<p><a href="/mix/ruby">ruby next</a> · <a href="/mix/card">mix hub</a> · <a href="/">home</a></p>
</body></html>""")
