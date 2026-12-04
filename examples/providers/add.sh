#!/usr/bin/env bash
# Adds one provider from this directory, and optionally its API key, through the
# admin API:  ./add.sh deepseek
set -euo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
NAME=${1:?usage: add.sh <provider>, one of the .json files in this directory}
FILE="$HERE/$NAME.json"
[ -f "$FILE" ] || { echo "unknown provider: $NAME" >&2; exit 2; }
: "${GORIZON_URL:=http://127.0.0.1:8080}"
: "${GORIZON_ADMIN_PASSWORD:?set GORIZON_ADMIN_PASSWORD}"

JAR=$(mktemp)
trap 'rm -f "$JAR"' EXIT

json_string() {
  local value=${1//\\/\\\\}
  printf '"%s"' "${value//\"/\\\"}"
}

# Bodies go through stdin so that secrets never show up in the process list.
post() {
  local reply
  if ! reply=$(curl -sS --fail-with-body -b "$JAR" -c "$JAR" -H "Content-Type: application/json" --data-binary @- "$GORIZON_URL$1"); then
    printf '%s
' "$reply" >&2
    return 1
  fi
  printf '%s' "$reply"
}

printf '{"password":%s,"code":%s}' "$(json_string "$GORIZON_ADMIN_PASSWORD")" "$(json_string "${GORIZON_ADMIN_CODE:-}")" |
  post /admin/login >/dev/null

BASE_URL=${PROVIDER_BASE_URL:-}
if [ -n "$BASE_URL" ]; then
  BODY=$(sed "s#\"base_url\": \"[^\"]*\"#\"base_url\": \"$BASE_URL\"#" "$FILE")
else
  BODY=$(cat "$FILE")
fi
ID=$(printf '%s' "$BODY" | post /admin/providers | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
[ -n "$ID" ] || { echo "the provider was not created" >&2; exit 1; }
echo "provider $NAME added with id $ID"

# Local servers need no key, but routing needs one row in the pool.
KEY=${PROVIDER_API_KEY:-}
if [ -z "$KEY" ] && grep -q '"auth_scheme": "none"' "$FILE"; then
  KEY=local
fi
if [ -z "$KEY" ]; then
  echo "no PROVIDER_API_KEY: add a key in the admin UI"
  exit 0
fi
printf '{"name":"main","api_key":%s,"weight":1}' "$(json_string "$KEY")" |
  post "/admin/providers/$ID/keys" >/dev/null
echo "key added"

if printf '{}' | post "/admin/providers/$ID/models/sync" >/dev/null; then
  echo "models synced"
else
  echo "model sync failed: add models in the admin UI" >&2
fi
