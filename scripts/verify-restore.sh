#!/usr/bin/env bash
set -euo pipefail

FILE="${1:-}"
: "${FILE:?Usage: verify-restore.sh <backup.dump>}"
: "${VERIFY_ADMIN_DSN:?Set VERIFY_ADMIN_DSN to a maintenance postgres:// connection string}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PSQL="${PSQL:-psql}"
PG_RESTORE="${PG_RESTORE:-pg_restore}"

if [[ ! -f "$FILE" ]]; then
  echo "Backup file not found: $FILE" >&2
  exit 1
fi

if [[ -f "$FILE.sha256" ]]; then
  (
    cd "$(dirname "$FILE")"
    if command -v sha256sum >/dev/null 2>&1; then
      sha256sum --check "$(basename "$FILE").sha256"
    else
      shasum -a 256 --check "$(basename "$FILE").sha256"
    fi
  )
fi

STAMP="$(date +%Y%m%d%H%M%S)"
TEMP_DB="keel_verify_${STAMP}_$$"
REPORT="$ROOT/backups/restore-verify-${STAMP}.json"
mkdir -p "$ROOT/backups"

TARGET_DSN="$(python3 - "$VERIFY_ADMIN_DSN" "$TEMP_DB" <<'PY'
import sys
from urllib.parse import urlsplit, urlunsplit

dsn, database = sys.argv[1], sys.argv[2]
parts = urlsplit(dsn)
if parts.scheme not in ("postgres", "postgresql"):
    raise SystemExit("VERIFY_ADMIN_DSN must be a postgres:// URL")
print(urlunsplit((parts.scheme, parts.netloc, "/" + database, parts.query, parts.fragment)))
PY
)"

cleanup() {
  "$PSQL" "$VERIFY_ADMIN_DSN" -v ON_ERROR_STOP=1 -c "DROP DATABASE IF EXISTS \"$TEMP_DB\" WITH (FORCE)" >/dev/null 2>&1 || true
}
trap cleanup EXIT

"$PSQL" "$VERIFY_ADMIN_DSN" -v ON_ERROR_STOP=1 -c "CREATE DATABASE \"$TEMP_DB\"" >/dev/null
"$PG_RESTORE" --exit-on-error --no-owner --no-privileges --dbname="$TARGET_DSN" "$FILE"

TABLE_COUNT="$("$PSQL" "$TARGET_DSN" -Atqc "select count(*) from information_schema.tables where table_schema = 'public'")"
MIGRATION_VERSION="$("$PSQL" "$TARGET_DSN" -Atqc "select version from schema_migrations limit 1")"
MIGRATION_DIRTY="$("$PSQL" "$TARGET_DSN" -Atqc "select dirty::text from schema_migrations limit 1")"
ADMIN_COUNT="$("$PSQL" "$TARGET_DSN" -Atqc "select count(*) from sys_users where deleted_at is null")"
ROLE_COUNT="$("$PSQL" "$TARGET_DSN" -Atqc "select count(*) from sys_roles where deleted_at is null")"
MENU_COUNT="$("$PSQL" "$TARGET_DSN" -Atqc "select count(*) from sys_menus where deleted_at is null")"
API_COUNT="$("$PSQL" "$TARGET_DSN" -Atqc "select count(*) from sys_apis where deleted_at is null")"
FILE_COUNT="$("$PSQL" "$TARGET_DSN" -Atqc "select count(*) from sys_files")"

if [[ "$TABLE_COUNT" -lt 20 || -z "$MIGRATION_VERSION" || ( "$MIGRATION_DIRTY" != "f" && "$MIGRATION_DIRTY" != "false" ) ]]; then
  echo "Restore verification failed: schema or migration state invalid" >&2
  exit 1
fi
if [[ "$ADMIN_COUNT" -lt 1 || "$ROLE_COUNT" -lt 1 || "$MENU_COUNT" -lt 1 || "$API_COUNT" -lt 1 ]]; then
  echo "Restore verification failed: seeded authorization data missing" >&2
  exit 1
fi

printf '{"backup":"%s","database":"%s","tables":%s,"migration_version":%s,"migration_dirty":false,"users":%s,"roles":%s,"menus":%s,"apis":%s,"files":%s,"verified_at":"%s"}\n' \
  "$(basename "$FILE")" "$TEMP_DB" "$TABLE_COUNT" "$MIGRATION_VERSION" "$ADMIN_COUNT" "$ROLE_COUNT" "$MENU_COUNT" "$API_COUNT" "$FILE_COUNT" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >"$REPORT"

echo "Restore verified in isolated database $TEMP_DB"
echo "Report: $REPORT"
