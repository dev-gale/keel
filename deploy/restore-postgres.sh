#!/usr/bin/env bash
set -euo pipefail

FILE="${1:-}"
: "${FILE:?Usage: restore-postgres.sh <backup.dump>}"
: "${RESTORE_DATABASE_DSN:?Set RESTORE_DATABASE_DSN to the target postgres:// connection string}"
if [[ ! -f "$FILE" ]]; then
  echo "Backup file not found: $FILE" >&2
  exit 1
fi
read -r -p "Restore a single-instance backup into an empty, provisioned new database? Type RESTORE: " CONFIRM
if [[ "$CONFIRM" != "RESTORE" ]]; then
  echo "Cancelled"
  exit 1
fi
PSQL="${PSQL:-psql}"
PG_RESTORE="${PG_RESTORE:-pg_restore}"

# The target already has public and keel_migrations. Restore their contents
# but keep the target's owner, schema permissions and default privileges.
LIST="$(mktemp)"
trap 'rm -f "$LIST"' EXIT
"$PG_RESTORE" --list "$FILE" | awk '
  $4 == "SCHEMA" && $5 == "-" && ($6 == "public" || $6 == "keel_migrations") { next }
  $4 == "TABLE" && $5 == "keel_migrations" && $6 == "schema_migrations" { found = 1 }
  { print }
  END { if (!found) exit 1 }
' >"$LIST" || { echo "Not a single-instance backup with private migration state" >&2; exit 1; }

READY="$("$PSQL" -X -Atq --dbname="$RESTORE_DATABASE_DSN" -v ON_ERROR_STOP=1 <<'SQL'
SELECT current_user = 'keel_migrator'
  AND EXISTS (SELECT FROM pg_namespace WHERE nspname = 'keel_migrations' AND nspowner = current_user::regrole)
  AND NOT EXISTS (
    SELECT FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname IN ('public', 'keel_migrations')
  );
SQL
)"
if [[ "$READY" != "t" ]]; then
  echo "Restore requires an empty, provisioned target and the keel_migrator role" >&2
  exit 1
fi
"$PG_RESTORE" --single-transaction --no-owner --no-privileges --use-list="$LIST" --dbname="$RESTORE_DATABASE_DSN" "$FILE"
echo "Restore completed"
