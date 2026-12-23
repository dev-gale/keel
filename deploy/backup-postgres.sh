#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
: "${BACKUP_DATABASE_DSN:?Set BACKUP_DATABASE_DSN to the new database owner URL (without migration options)}"
PG_DUMP="${PG_DUMP:-pg_dump}"
PG_RESTORE="${PG_RESTORE:-pg_restore}"
umask 077
mkdir -p "$ROOT/backups"
STAMP="$(date +%Y%m%d-%H%M%S)"
FILE="$ROOT/backups/postgres-$STAMP.dump"

"$PG_DUMP" --format=custom --no-owner --no-privileges --file="$FILE" "$BACKUP_DATABASE_DSN"
"$PG_RESTORE" --list "$FILE" >/dev/null

if command -v sha256sum >/dev/null 2>&1; then
  HASH="$(sha256sum "$FILE" | awk '{print $1}')"
else
  HASH="$(shasum -a 256 "$FILE" | awk '{print $1}')"
fi
printf '%s  %s\n' "$HASH" "$(basename "$FILE")" >"$FILE.sha256"

SIZE="$(wc -c <"$FILE" | tr -d ' ')"
printf '{"file":"%s","sha256":"%s","size_bytes":%s,"created_at":"%s"}\n' \
  "$(basename "$FILE")" "$HASH" "$SIZE" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >"$FILE.meta.json"

echo "Backup written to $FILE"
echo "SHA-256: $HASH"
