#!/usr/bin/env bash
# Watcher — reports wall file size/lines and appends a shell note (pure bash).
set -e
ROOT="${DOCUMENT_ROOT:-.}"
DATA="$ROOT/data"
mkdir -p "$DATA"
WALL="$DATA/wall.jsonl"
VISITS="$DATA/visits.json"
PI="${PATH_INFO:-}"
TS=$(date -u +"%Y-%m-%dT%H:%M:%SZ" 2>/dev/null || date)

# Append shell message (minimal JSON, no jq required)
TEXT="Shell measured the wall"
printf '{"ts":"%s","from":"shell","text":"%s","path":"%s","role":"watcher"}\n' \
  "$TS" "$TEXT" "$PI" >> "$WALL"

# Visit bump: prefer python (always on PATH for this demo) so we merge visits.json
# without clobbering other languages. Fall back to pure-bash key rewrite.
COUNT=1
if command -v python3 >/dev/null 2>&1 || command -v python >/dev/null 2>&1; then
  PY=$(command -v python3 2>/dev/null || command -v python)
  COUNT=$("$PY" -c "
import json, pathlib
p = pathlib.Path(r'''$VISITS''')
v = {}
if p.exists():
    try: v = json.loads(p.read_text(encoding='utf-8') or '{}')
    except Exception: v = {}
v['shell'] = int(v.get('shell', 0)) + 1
p.write_text(json.dumps(v, indent=2), encoding='utf-8')
print(v['shell'])
" 2>/dev/null || echo 1)
else
  prev=$(grep -oE '"shell"[[:space:]]*:[[:space:]]*[0-9]+' "$VISITS" 2>/dev/null | head -1 | grep -oE '[0-9]+$' || true)
  if [[ -n "$prev" ]]; then COUNT=$((prev + 1)); fi
fi

LINES=0
BYTES=0
AUTHORS=0
if [[ -f "$WALL" ]]; then
  LINES=$(wc -l < "$WALL" 2>/dev/null | tr -d ' ' || echo 0)
  BYTES=$(wc -c < "$WALL" 2>/dev/null | tr -d ' ' || echo 0)
  AUTHORS=$(grep -oE '"from"[[:space:]]*:[[:space:]]*"[^"]+"' "$WALL" 2>/dev/null | sort -u | wc -l | tr -d ' ')
fi

echo "Content-Type: text/html; charset=utf-8"
echo
echo "<!DOCTYPE html>"
echo "<html lang=\"en\"><head><meta charset=\"utf-8\"><title>Shell watcher</title>"
echo "<link rel=\"stylesheet\" href=\"/assets/style.css\"></head><body>"
echo "<p class=\"pill\">bash · watcher</p>"
echo "<h1>Shell measured the shared wall</h1>"
echo "<div class=\"card\">"
echo "<table>"
echo "<tr><th>wall.jsonl lines</th><td><code>$LINES</code></td></tr>"
echo "<tr><th>wall.jsonl bytes</th><td><code>$BYTES</code></td></tr>"
echo "<tr><th>distinct authors (grep)</th><td><code>$AUTHORS</code></td></tr>"
echo "<tr><th>PATH_INFO</th><td><code>$PI</code></td></tr>"
echo "<tr><th>shell visits</th><td><code>$COUNT</code></td></tr>"
echo "</table>"
echo "<p class=\"muted\">Appended a wall line + merged shell into visits.json for the hub.</p>"
echo "</div>"
echo "<p><a href=\"/board\">ERB board</a> · <a href=\"/pl/hello\">Perl stats</a> · <a href=\"/\">hub</a></p>"
echo "</body></html>"
