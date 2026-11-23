#!/usr/bin/env sh
set -eu
: "${OPENAI_BASE_URL:=http://127.0.0.1:8080/v1}"
: "${OPENAI_API_KEY:?set OPENAI_API_KEY to a Gorizon client key}"
: "${GORIZON_MODEL:=mock-gpt}"

curl -fsS "$OPENAI_BASE_URL/chat/completions" \
  -H "Authorization: Bearer $OPENAI_API_KEY" \
  -H "Content-Type: application/json" \
  -d "{\"model\":\"$GORIZON_MODEL\",\"messages\":[{\"role\":\"user\",\"content\":\"hello\"}]}"
