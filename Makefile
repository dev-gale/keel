SHELL := /bin/bash
CONFIG ?= ../configs/server.local.yaml

.PHONY: dev-server dev-web test test-race lint build migrate-up compose-up compose-down backup restore verify-restore check-files check

dev-server:
	cd server && go run ./cmd/api -config $(CONFIG)

dev-web:
	cd frontend && npm run dev

test:
	cd server && go test ./...

test-race:
	cd server && go test -race ./...

lint:
	cd server && go vet ./...
	cd frontend && npm run typecheck && npm run lint

build:
	cd server && go build ./...
	cd frontend && npm run build

migrate-up:
	cd server && go run ./cmd/migrate -config $(CONFIG)

compose-up:
	docker compose up -d

compose-down:
	docker compose down

backup:
	./scripts/backup-postgres.sh

restore:
	./scripts/restore-postgres.sh "$(FILE)"

verify-restore:
	./scripts/verify-restore.sh "$(FILE)"

check-files:
	./scripts/check-file-consistency.sh

check:
	./scripts/check.sh
