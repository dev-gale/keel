#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if (( $# != 0 )); then
  echo 'Usage: set MIGRATION_DATABASE_DSN and run migrate.sh without arguments' >&2
  exit 2
fi
: "${MIGRATION_DATABASE_DSN:?Set MIGRATION_DATABASE_DSN to the migration role URL for the new database}"
cd "$ROOT/server"
exec go run ./cmd/migrate
