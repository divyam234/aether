#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

API_PORT="${AETHER_API_PORT:-18080}"
WEB_PORT="${AETHER_WEB_PORT:-15173}"
export AETHER_LISTEN_ADDR="127.0.0.1:${API_PORT}"
export AETHER_ADDR="127.0.0.1:${API_PORT}"
export AETHER_JWT_SECRET="${AETHER_JWT_SECRET:-e2e-test-jwt-secret-32-chars-minimum-1234}"
export AETHER_DATA_DIR="$(mktemp -d /tmp/aether-e2e-data-XXXXXX)"
export AETHER_CACHE_DIR="${AETHER_DATA_DIR}/cache"
export AETHER_DB_SCHEMA="aether"
export AETHER_OFFLINE_DISCOVERY="1"
unset AETHER_WEB_DIR
export AETHER_API_URL="http://127.0.0.1:${API_PORT}"
export AETHER_WEB_URL="http://127.0.0.1:${WEB_PORT}"

API_PID=""
WEB_PID=""

cleanup() {
  if [ -n "$WEB_PID" ]; then kill "$WEB_PID" 2>/dev/null || true; fi
  if [ -n "$API_PID" ]; then kill "$API_PID" 2>/dev/null || true; fi
  rm -rf "$AETHER_DATA_DIR"
}
trap cleanup EXIT

if [ ! -x "$ROOT_DIR/bin/aether" ]; then
  echo "Building bin/aether..."
  mkdir -p "$ROOT_DIR/bin"
  CGO_ENABLED=1 go build -trimpath -o "$ROOT_DIR/bin/aether" ./cmd/aether
fi

echo "Running migrations..."
"$ROOT_DIR/bin/aether" migrate up

echo "Starting AETHER API on ${AETHER_API_URL}..."
"$ROOT_DIR/bin/aether" serve >"$AETHER_DATA_DIR/api.log" 2>&1 &
API_PID=$!

for i in $(seq 1 60); do
  if curl -sf "${AETHER_API_URL}/api/v1/health" >/dev/null 2>&1; then
    break
  fi
  sleep 0.25
done

if ! curl -sf "${AETHER_API_URL}/api/v1/health" >/dev/null 2>&1; then
  echo "API failed to start. Log:"
  cat "$AETHER_DATA_DIR/api.log"
  exit 1
fi

echo "Starting Vite dev server on ${AETHER_WEB_URL}..."
bun run --cwd "$ROOT_DIR/web" vite --host 127.0.0.1 --port "$WEB_PORT" --strictPort --bypass-lock >"$AETHER_DATA_DIR/web.log" 2>&1 &
WEB_PID=$!

for i in $(seq 1 60); do
  if curl -sf "${AETHER_WEB_URL}" >/dev/null 2>&1; then
    break
  fi
  sleep 0.25
done

if ! curl -sf "${AETHER_WEB_URL}" >/dev/null 2>&1; then
  echo "Vite failed to start. Log:"
  cat "$AETHER_DATA_DIR/web.log"
  exit 1
fi

echo "Running Playwright Chromium E2E tests..."
bun run --cwd "$ROOT_DIR/web" test:e2e
