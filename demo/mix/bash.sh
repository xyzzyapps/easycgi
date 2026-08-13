#!/usr/bin/env bash
# mix/bash — first/last from-tags + line count (chain closer).
ROOT="${DOCUMENT_ROOT:-.}"
DATA="$ROOT/data"
mkdir -p "$DATA"
WALL="$DATA/wall.jsonl"
TS=$(date -u +"%Y-%m-%dT%H:%M:%SZ" 2>/dev/null || echo unknown)
N=0
FIRST="none"
LAST="none"
if [[ -f "$WALL" ]]; then
  N=$(wc -l < "$WALL" | tr -d ' ')
  FIRST=$(grep -oE '"from"[[:space:]]*:[[:space:]]*"[^"]+"' "$WALL" 2>/dev/null | head -1 | sed 's/.*"\([^"]*\)"$/\1/')
  LAST=$(grep -oE '"from"[[:space:]]*:[[:space:]]*"[^"]+"' "$WALL" 2>/dev/null | tail -1 | sed 's/.*"\([^"]*\)"$/\1/')
  [[ -z "$FIRST" ]] && FIRST=none
  [[ -z "$LAST" ]] && LAST=none
fi
TEXT="mix/bash closed the chain: lines=$N first=$FIRST last=$LAST"
# escape quotes for JSON
ESC=$(printf '%s' "$TEXT" | sed 's/\\/\\\\/g; s/"/\\"/g')
printf '{"ts":"%s","from":"mix-bash","text":"%s","path":"%s","folder":"mix","role":"closer"}\n' \
  "$TS" "$ESC" "${PATH_INFO:-}" >> "$WALL"
echo "Content-Type: text/html; charset=utf-8"
echo
echo "<!DOCTYPE html><html><head><meta charset=utf-8><link rel=stylesheet href=/assets/style.css></head><body>"
echo "<p class=pill>mix · bash · closer</p><h1>mix/bash</h1>"
echo "<div class=card><pre>$TEXT</pre>"
echo "<p class=muted>First and last authors on the shared log — then posts a closer note.</p></div>"
echo "<p><a href=/mix/python>python again</a> · <a href=/mix/card>mix hub</a> · <a href=/>home</a></p>"
echo "</body></html>"
