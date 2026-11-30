#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

echo "==> Go formatting/vet/tests"
cd "$ROOT/server"
test -z "$(gofmt -l ./cmd ./internal ./migrations)" || { echo "Run gofmt on the files listed above"; exit 1; }
go vet ./...
go test ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...

echo "==> Frontend typecheck/lint/build"
cd "$ROOT/frontend"
npm run typecheck
npm run lint
npm run build

echo "All checks passed"
