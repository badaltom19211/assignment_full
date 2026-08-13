#!/usr/bin/env sh
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)

if ! command -v pnpm >/dev/null 2>&1; then
  echo "pnpm is required. Install it with: corepack enable pnpm" >&2
  exit 1
fi

if [ ! -d "$ROOT_DIR/frontend/node_modules" ]; then
  echo "Frontend dependencies are missing. Run 'make setup' first." >&2
  exit 1
fi

cleanup() {
  trap - INT TERM EXIT
  kill "$API_PID" "$WEB_PID" 2>/dev/null || true
  wait "$API_PID" "$WEB_PID" 2>/dev/null || true
}
trap cleanup INT TERM EXIT

(
  cd "$ROOT_DIR/backend"
  DATA_FILE="$ROOT_DIR/data/runs.json" go run ./cmd/server
) &
API_PID=$!

(
  cd "$ROOT_DIR/frontend"
  pnpm run dev
) &
WEB_PID=$!

echo "DeployCheck is starting at http://127.0.0.1:5173"
wait "$API_PID" "$WEB_PID"

