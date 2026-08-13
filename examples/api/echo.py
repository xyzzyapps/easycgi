#!/usr/bin/env python3
"""Visit /api/echo or /api/echo/x/y"""
import os
import sys

print("Content-Type: text/plain")
print()
print("script = api/echo.py")
print("PATH_INFO =", os.environ.get("PATH_INFO", ""))
# body for POST
if os.environ.get("REQUEST_METHOD") == "POST":
    length = int(os.environ.get("CONTENT_LENGTH") or 0)
    body = sys.stdin.read(length)
    print("BODY =", repr(body))
