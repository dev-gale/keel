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

TARGET_DSN="$(VERIFY_ADMIN_DSN="$VERIFY_ADMIN_DSN" python3 - "$TEMP_DB" <<'PY'
import os
import sys
from urllib.parse import parse_qsl, urlsplit, urlunsplit

parts = urlsplit(os.environ["VERIFY_ADMIN_DSN"])
if parts.scheme not in ("postgres", "postgresql") or parts.path != "/postgres":
    raise SystemExit("VERIFY_ADMIN_DSN must name the postgres maintenance database")
if any(key in ("dbname", "database", "service") for key, _ in parse_qsl(parts.query)):
    raise SystemExit("VERIFY_ADMIN_DSN must specify the database in the URL path only")
print(urlunsplit((parts.scheme, parts.netloc, "/" + sys.argv[1], parts.query, parts.fragment)))
PY
)"

cleanup() {
  "$PSQL" -X "$VERIFY_ADMIN_DSN" -v ON_ERROR_STOP=1 -c "DROP DATABASE IF EXISTS \"$TEMP_DB\" WITH (FORCE)" >/dev/null
}

"$PSQL" -X "$VERIFY_ADMIN_DSN" -v ON_ERROR_STOP=1 -c "CREATE DATABASE \"$TEMP_DB\" TEMPLATE template0" >/dev/null
trap cleanup EXIT
"$PG_RESTORE" --single-transaction --no-owner --no-privileges --dbname="$TARGET_DSN" "$FILE"

TABLE_COUNT="$("$PSQL" -X "$TARGET_DSN" -Atqc "select count(*) from information_schema.tables where table_schema = 'public'")"
MIGRATION_VERSION="$("$PSQL" -X "$TARGET_DSN" -Atqc "select version from keel_migrations.schema_migrations")"
MIGRATION_DIRTY="$("$PSQL" -X "$TARGET_DSN" -Atqc "select dirty::text from keel_migrations.schema_migrations")"
ADMIN_COUNT="$("$PSQL" -X "$TARGET_DSN" -Atqc "select count(*) from sys_users where deleted_at is null")"
ROLE_COUNT="$("$PSQL" -X "$TARGET_DSN" -Atqc "select count(*) from sys_roles where deleted_at is null")"
MENU_COUNT="$("$PSQL" -X "$TARGET_DSN" -Atqc "select count(*) from sys_menus where deleted_at is null")"
API_COUNT="$("$PSQL" -X "$TARGET_DSN" -Atqc "select count(*) from sys_apis where deleted_at is null")"
FILE_COUNT="$("$PSQL" -X "$TARGET_DSN" -Atqc "select count(*) from sys_files")"

if [[ ! "$MIGRATION_VERSION" =~ ^[0-9]+$ || "$MIGRATION_VERSION" -lt 16 || "$MIGRATION_DIRTY" != "false" ]]; then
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
