#!/usr/bin/env python3
"""Echo API — mirrors the request; optional ?wall=1 also posts a note."""
import json
import os
import sys
from pathlib import Path
from urllib.parse import parse_qs

sys.path.insert(0, str(Path(os.environ.get("DOCUMENT_ROOT", ".")).resolve() / "lib"))
import wall as W  # noqa: E402

n = int(os.environ.get("CONTENT_LENGTH") or 0)
body = sys.stdin.read(n) if n else ""
qs = parse_qs(os.environ.get("QUERY_STRING") or "")
payload = {
    "ok": True,
    "method": os.environ.get("REQUEST_METHOD"),
    "script": os.environ.get("SCRIPT_NAME"),
    "path_info": os.environ.get("PATH_INFO"),
    "query": os.environ.get("QUERY_STRING"),
    "body": body,
    "wall_messages": len(W.read_messages(1000)),
}
if qs.get("wall"):
    W.append_message(
        "echo-api",
        f"Echo API hit PATH_INFO={os.environ.get('PATH_INFO') or '/'}",
        {"role": "api"},
    )
    payload["posted_to_wall"] = True

print("Content-Type: application/json; charset=utf-8")
print()
print(json.dumps(payload, indent=2))
