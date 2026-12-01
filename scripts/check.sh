#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

echo "==> Migration filenames and versions"
bash "$ROOT/scripts/check-migrations.sh" "$@"

echo "==> Go formatting/vet/tests"
cd "$ROOT/server"
test -z "$(gofmt -l ./cmd ./internal ./migrations)" || { echo "Run gofmt on the files listed above"; exit 1; }
go vet ./...
go test ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...

echo "==> Frontend tests/typecheck/lint/build"
cd "$ROOT/frontend"
npm test
npm run typecheck
npm run lint
npm run build

echo "==> Website typecheck/build"
cd "$ROOT/website"
npm run check
npm run build

echo "All checks passed"
