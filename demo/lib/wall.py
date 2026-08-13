"""Shared wall helpers for Python CGI scripts (same process import via path)."""
import json
import os
import time
from pathlib import Path


def data_dir() -> Path:
    root = os.environ.get("DOCUMENT_ROOT") or os.getcwd()
    d = Path(root) / "data"
    d.mkdir(parents=True, exist_ok=True)
    return d


def wall_path() -> Path:
    return data_dir() / "wall.jsonl"


def visits_path() -> Path:
    return data_dir() / "visits.json"


def append_message(source: str, text: str, extra: dict | None = None) -> dict:
    msg = {
        "ts": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "from": source,
        "text": text,
        "path": os.environ.get("PATH_INFO") or "",
        "query": os.environ.get("QUERY_STRING") or "",
    }
    if extra:
        msg.update(extra)
    with wall_path().open("a", encoding="utf-8") as f:
        f.write(json.dumps(msg, ensure_ascii=False) + "\n")
    bump_visit(source)
    return msg


def bump_visit(source: str) -> dict:
    p = visits_path()
    visits = {}
    if p.exists():
        try:
            visits = json.loads(p.read_text(encoding="utf-8") or "{}")
        except json.JSONDecodeError:
            visits = {}
    visits[source] = int(visits.get(source, 0)) + 1
    p.write_text(json.dumps(visits, indent=2), encoding="utf-8")
    return visits


def read_messages(limit: int = 50) -> list[dict]:
    p = wall_path()
    if not p.exists():
        return []
    lines = p.read_text(encoding="utf-8", errors="replace").splitlines()
    out = []
    for line in lines[-limit:]:
        line = line.strip()
        if not line:
            continue
        try:
            out.append(json.loads(line))
        except json.JSONDecodeError:
            continue
    return list(reversed(out))


def read_visits() -> dict:
    p = visits_path()
    if not p.exists():
        return {}
    try:
        return json.loads(p.read_text(encoding="utf-8") or "{}")
    except json.JSONDecodeError:
        return {}
