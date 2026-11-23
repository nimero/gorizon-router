#!/usr/bin/env python3
"""OpenAI Chat Completions through Gorizon using only the standard library."""
import json
import os
import urllib.request

base = os.environ.get("OPENAI_BASE_URL", "http://127.0.0.1:8080/v1")
key = os.environ["OPENAI_API_KEY"]
body = json.dumps({
    "model": os.environ.get("GORIZON_MODEL", "mock-gpt"),
    "messages": [{"role": "user", "content": "hello"}],
}).encode()
request = urllib.request.Request(
    base.rstrip("/") + "/chat/completions",
    data=body,
    headers={"Authorization": "Bearer " + key, "Content-Type": "application/json"},
)
with urllib.request.urlopen(request, timeout=60) as response:
    payload = json.load(response)
print(payload["choices"][0]["message"]["content"])
