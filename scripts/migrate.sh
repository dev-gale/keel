#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CONFIG="${SERVER_CONFIG:-configs/server.local.yaml}"
cd "$ROOT/server"
exec go run ./cmd/migrate -config "../$CONFIG"
