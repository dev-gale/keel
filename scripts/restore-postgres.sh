#!/usr/bin/env bash
set -euo pipefail

FILE="${1:-}"
: "${FILE:?Usage: restore-postgres.sh <backup.dump>}"
: "${RESTORE_DATABASE_DSN:?Set RESTORE_DATABASE_DSN to the target postgres:// connection string}"
if [[ ! -f "$FILE" ]]; then
  echo "Backup file not found: $FILE" >&2
  exit 1
fi
read -r -p "Restore into the configured database? This overwrites matching objects. Type RESTORE: " CONFIRM
if [[ "$CONFIRM" != "RESTORE" ]]; then
  echo "Cancelled"
  exit 1
fi
PG_RESTORE="${PG_RESTORE:-pg_restore}"
"$PG_RESTORE" --clean --if-exists --no-owner --no-privileges --dbname="$RESTORE_DATABASE_DSN" "$FILE"
echo "Restore completed"
