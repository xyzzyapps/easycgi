#!/usr/bin/env python3
"""Visit /hello or /hello/world (PATH_INFO=/world)"""
import os

print("Content-Type: text/html")
print()
print("<h1>hello</h1>")
print("<pre>")
print("PATH_INFO =", repr(os.environ.get("PATH_INFO", "")))
print("QUERY     =", repr(os.environ.get("QUERY_STRING", "")))
print("</pre>")
