#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CONFIG="${SERVER_CONFIG:-configs/server.local.yaml}"
if [[ "$CONFIG" != /* ]]; then
  CONFIG="$ROOT/$CONFIG"
fi
cd "$ROOT/server"

# Initialize the new database separately with make migrate-up.
unset MIGRATION_DATABASE_DSN MIGRATION_DB_PASSWORD POSTGRES_PASSWORD
unset BACKUP_DATABASE_DSN RESTORE_DATABASE_DSN VERIFY_ADMIN_DSN
go run ./cmd/api -config "$CONFIG" &
API_PID=$!
trap 'kill $API_PID 2>/dev/null || true' EXIT

cd "$ROOT/frontend"
npm run dev
