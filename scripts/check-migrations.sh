#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if (( $# > 1 )); then
  printf 'Usage: %s [base-ref]\n' "$0" >&2
  exit 2
fi

base_files=''
if (( $# == 1 )); then
  base_commit=$(git -C "$ROOT" rev-parse --verify --end-of-options "$1^{commit}")
  base_files=$(git -C "$ROOT" ls-tree --name-only "$base_commit" -- server/migrations/)
fi

shopt -s nullglob
files=("$ROOT"/server/migrations/*.sql)
if (( ${#files[@]} == 0 )); then
  printf 'No SQL migrations found\n' >&2
  exit 1
fi

printf '%s\n' "${files[@]##*/}" | BASE_FILES="$base_files" awk '
function fail(message) {
  print message > "/dev/stderr"
  failed = 1
}
BEGIN {
  n = split(ENVIRON["BASE_FILES"], paths, "\n")
  for (i = 1; i <= n; i++) {
    name = paths[i]
    sub(/^server\/migrations\//, "", name)
    if (name !~ /^[0-9]+_.*\.(up|down)\.sql$/) continue
    base[name] = 1
    split(name, fields, "_")
    if (fields[1] + 0 > max) max = fields[1] + 0
  }
}
{
  name = $0
  if (name !~ /^[0-9][0-9][0-9][0-9][0-9][0-9]_[a-z0-9]+(_[a-z0-9]+)*\.(up|down)\.sql$/) {
    fail("Invalid migration filename: " name)
    next
  }
  version = substr(name, 1, 6) + 0
  prefix = name
  sub(/\.(up|down)\.sql$/, "", prefix)
  if (version == 0) fail("Migration version must be positive: " name)
  if (version in prefixes && prefixes[version] != prefix) {
    fail("Duplicate migration version: " prefixes[version] " and " prefix)
  }
  prefixes[version] = prefix
  seen[name] = 1
  if (!(name in base) && version <= max) {
    fail("New migration " name " must be newer than base version " max)
  }
}
END {
  for (version in prefixes) {
    prefix = prefixes[version]
    if (!(prefix ".up.sql" in seen) || !(prefix ".down.sql" in seen)) {
      fail("Missing up/down migration pair: " prefix)
    }
  }
  if (failed) exit 1
  print "Migration filenames and versions OK"
}'
