#!/usr/bin/env bash
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
TMP=$(mktemp -d)
EXE=""
DATA_ROOT="$TMP"
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*)
    EXE=".exe"
    DATA_ROOT=$(cygpath -w "$TMP")
    ;;
esac
MOCK_PORT=18081
GORIZON_PORT=18080
GORIZON_URL="http://127.0.0.1:${GORIZON_PORT}"
MOCK_URL="http://127.0.0.1:${MOCK_PORT}"

cleanup() {
  kill "${GORIZON_PID:-}" "${MOCK_PID:-}" 2>/dev/null || true
  wait "${GORIZON_PID:-}" "${MOCK_PID:-}" 2>/dev/null || true
  rm -rf "$TMP"
}
trap cleanup EXIT

cd "$ROOT"
go build -o "$TMP/gorizon$EXE" ./cmd/gorizon
go build -o "$TMP/mock$EXE" ./examples/mock

MOCK_ADDR="127.0.0.1:${MOCK_PORT}" "$TMP/mock$EXE" >"$TMP/mock.log" 2>&1 &
MOCK_PID=$!

GORIZON_DATA_DIR="$DATA_ROOT/data" \
GORIZON_PORT="$GORIZON_PORT" \
GORIZON_MASTER_KEY="abababababababababababababababababababababababababababababababab" \
GORIZON_ADMIN_PASSWORD=smoke-password \
"$TMP/gorizon$EXE" serve >"$TMP/gorizon.log" 2>&1 &
GORIZON_PID=$!

sleep 0.2
if ! kill -0 "$MOCK_PID" 2>/dev/null; then
  cat "$TMP/mock.log" >&2
  exit 1
fi
if ! kill -0 "$GORIZON_PID" 2>/dev/null; then
  cat "$TMP/gorizon.log" >&2
  exit 1
fi

for _ in $(seq 1 60); do
  if curl -fsS "$GORIZON_URL/healthz" >/dev/null 2>&1 && curl -fsS "$MOCK_URL/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 0.5
done
curl -fsS "$GORIZON_URL/healthz" >/dev/null || {
  echo "gorizon did not become healthy" >&2
  cat "$TMP/gorizon.log" >&2
  exit 1
}

COOKIE="$TMP/cookies.txt"
curl -fsS -c "$COOKIE" -X POST "$GORIZON_URL/admin/login" \
  -H 'Content-Type: application/json' \
  -d '{"password":"smoke-password"}' >/dev/null

admin() {
  curl -fsS -b "$COOKIE" -H 'Content-Type: application/json' "$@"
}

admin -X POST "$GORIZON_URL/admin/providers" -d "{
  \"name\":\"mock\",\"type\":\"openai\",\"base_url\":\"$MOCK_URL\",
  \"api_protocol\":\"openai\",\"supports_responses\":true,\"enabled\":true,
  \"key_rotation\":\"round_robin\",\"auto_sync_models\":false
}" >/dev/null

admin -X POST "$GORIZON_URL/admin/providers/1/keys" \
  -d '{"name":"mock","api_key":"sk-mock","weight":1}' >/dev/null

admin -X POST "$GORIZON_URL/admin/providers/1/models" -d '{
  "model_id":"mock-gpt","alias":"mock-gpt","modality":"chat",
  "input_price":1,"output_price":2,"currency":"USD","enabled":true
}' >/dev/null

ISSUED=$(admin -X POST "$GORIZON_URL/admin/client-keys" -d '{
  "name":"smoke","allowed_models":["mock-gpt"],"active":true
}')
CLIENT_KEY=$(printf '%s' "$ISSUED" | sed -n 's/.*"key":"\([^"]*\)".*/\1/p')
test -n "$CLIENT_KEY"

export OPENAI_BASE_URL="$GORIZON_URL/v1"
export OPENAI_API_KEY="$CLIENT_KEY"
export GORIZON_BASE_URL="$GORIZON_URL"
export ANTHROPIC_AUTH_TOKEN="$CLIENT_KEY"
export GORIZON_MODEL=mock-gpt

if python3 -c 'import sys; print("ok")' 2>/dev/null | grep -qx ok; then
  test "$(python3 examples/openai-python/main.py)" = "hello"
  test "$(python3 examples/anthropic-python/main.py)" = "hello"
fi
sh examples/curl/request.sh | grep -q '"content":"hello"'
sh examples/responses/request.sh | grep -q '"output_text"'
if command -v node >/dev/null 2>&1; then
  test "$(node examples/openai-node/index.mjs)" = "hello"
fi

curl -fsSN "$OPENAI_BASE_URL/chat/completions" \
  -H "Authorization: Bearer $OPENAI_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"mock-gpt","stream":true,"messages":[{"role":"user","content":"hello"}]}' \
  | grep -q 'data: \[DONE\]'

echo "examples smoke: ok"
