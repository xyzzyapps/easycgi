#!/usr/bin/env python3
"""CGI index — visit / or /index"""
import os

print("Content-Type: text/plain")
print()
print("easycgi works")
print("SCRIPT_NAME =", os.environ.get("SCRIPT_NAME"))
print("PATH_INFO   =", os.environ.get("PATH_INFO"))
print("QUERY_STRING=", os.environ.get("QUERY_STRING"))
