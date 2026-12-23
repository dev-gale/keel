#!/usr/bin/env bash
set -euo pipefail

: "${DATABASE_DSN:?Set DATABASE_DSN to a postgres:// connection string}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
STORAGE_ROOT="${LOCAL_STORAGE_ROOT:-$ROOT/server/data/keel-single/uploads}"
PSQL="${PSQL:-psql}"

if [[ ! -d "$STORAGE_ROOT" ]]; then
  echo "Local storage root does not exist: $STORAGE_ROOT" >&2
  exit 1
fi
STORAGE_ROOT="$(cd "$STORAGE_ROOT" && pwd -P)"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

"$PSQL" -X "$DATABASE_DSN" -Atqc "select object_key from sys_files where provider = 'local'" | sed '/^$/d' | sort >"$TMP_DIR/db.keys"

find "$STORAGE_ROOT" -type f ! -name '.upload-*' -print | while IFS= read -r path; do
  printf '%s\n' "${path#"$STORAGE_ROOT"/}"
done | sort >"$TMP_DIR/disk.keys"

comm -23 "$TMP_DIR/db.keys" "$TMP_DIR/disk.keys" >"$TMP_DIR/missing.keys"
comm -13 "$TMP_DIR/db.keys" "$TMP_DIR/disk.keys" >"$TMP_DIR/orphan.keys"

DB_COUNT="$(wc -l <"$TMP_DIR/db.keys" | tr -d ' ')"
DISK_COUNT="$(wc -l <"$TMP_DIR/disk.keys" | tr -d ' ')"
MISSING_COUNT="$(wc -l <"$TMP_DIR/missing.keys" | tr -d ' ')"
ORPHAN_COUNT="$(wc -l <"$TMP_DIR/orphan.keys" | tr -d ' ')"

mkdir -p "$ROOT/backups"
REPORT="$ROOT/backups/file-consistency-$(date +%Y%m%d%H%M%S).json"
printf '{"storage_root":"%s","database_objects":%s,"disk_objects":%s,"missing_objects":%s,"orphan_objects":%s,"checked_at":"%s"}\n' \
  "$STORAGE_ROOT" "$DB_COUNT" "$DISK_COUNT" "$MISSING_COUNT" "$ORPHAN_COUNT" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >"$REPORT"

if [[ "$MISSING_COUNT" -gt 0 ]]; then
  echo "Missing storage objects (present in database, absent on disk):" >&2
  sed -n '1,20p' "$TMP_DIR/missing.keys" >&2
fi
if [[ "$ORPHAN_COUNT" -gt 0 ]]; then
  echo "Orphan storage objects (present on disk, absent in database):" >&2
  sed -n '1,20p' "$TMP_DIR/orphan.keys" >&2
fi

echo "File consistency report: $REPORT"
if [[ "$MISSING_COUNT" -gt 0 || "$ORPHAN_COUNT" -gt 0 ]]; then
  exit 1
fi
echo "File metadata and local objects are consistent"
