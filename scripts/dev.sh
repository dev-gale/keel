#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CONFIG="${SERVER_CONFIG:-configs/server.local.yaml}"
cd "$ROOT/server"

go run ./cmd/api -config "../$CONFIG" &
API_PID=$!
trap 'kill $API_PID 2>/dev/null || true' EXIT

cd "$ROOT/frontend"
npm run dev
