#!/usr/bin/env python3
"""
Shared message wall API — every language demo reads/writes the same JSONL log.

  GET  /api/wall           → { messages, visits }
  GET  /api/wall/recent    → last messages only
  POST /api/wall           → body text/plain or form field "text" / "from"
"""
import json
import os
import sys
from pathlib import Path
from urllib.parse import parse_qs

# Allow importing demo/lib
sys.path.insert(0, str(Path(os.environ.get("DOCUMENT_ROOT", ".")).resolve() / "lib"))
import wall as W  # noqa: E402


def main():
    method = os.environ.get("REQUEST_METHOD", "GET").upper()
    path_info = os.environ.get("PATH_INFO") or ""

    if method == "POST":
        n = int(os.environ.get("CONTENT_LENGTH") or 0)
        raw = sys.stdin.read(n) if n else ""
        ctype = os.environ.get("CONTENT_TYPE") or ""
        source = "api"
        text = raw.strip()
        if "application/x-www-form-urlencoded" in ctype:
            q = parse_qs(raw, keep_blank_values=True)
            text = (q.get("text") or q.get("message") or [text])[0]
            source = (q.get("from") or q.get("source") or [source])[0]
        elif "application/json" in ctype and raw.strip().startswith("{"):
            try:
                obj = json.loads(raw)
                text = str(obj.get("text") or obj.get("message") or text)
                source = str(obj.get("from") or obj.get("source") or source)
            except json.JSONDecodeError:
                pass
        if not text:
            text = "(empty post)"
        msg = W.append_message(source, text, {"via": "POST /api/wall"})
        print("Content-Type: application/json; charset=utf-8")
        print()
        print(json.dumps({"ok": True, "message": msg, "visits": W.read_visits()}, indent=2))
        return

    # GET
    msgs = W.read_messages(30)
    visits = W.read_visits()
    print("Content-Type: application/json; charset=utf-8")
    print()
    if path_info.rstrip("/").endswith("recent") or path_info == "/recent":
        print(json.dumps({"messages": msgs[:10]}, indent=2))
    else:
        print(json.dumps({
            "messages": msgs,
            "visits": visits,
            "total_messages": len(msgs),
            "hint": "POST text to /api/wall — other demos append here too",
        }, indent=2))


if __name__ == "__main__":
    main()
