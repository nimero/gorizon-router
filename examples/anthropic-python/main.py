#!/usr/bin/env python3
"""Anthropic Messages through Gorizon using only the standard library."""
import json
import os
import urllib.request

base = os.environ.get("GORIZON_BASE_URL", "http://127.0.0.1:8080")
key = os.environ["ANTHROPIC_AUTH_TOKEN"]
body = json.dumps({
    "model": os.environ.get("GORIZON_MODEL", "mock-gpt"),
    "max_tokens": 64,
    "messages": [{"role": "user", "content": "hello"}],
}).encode()
request = urllib.request.Request(
    base.rstrip("/") + "/v1/messages",
    data=body,
    headers={
        "x-api-key": key,
        "anthropic-version": "2023-06-01",
        "Content-Type": "application/json",
    },
)
with urllib.request.urlopen(request, timeout=60) as response:
    payload = json.load(response)
print(payload["content"][0]["text"])
