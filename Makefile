SHELL := /bin/bash
CONFIG ?= ../configs/server.local.yaml

.PHONY: dev-server dev-web test test-race lint migrate-up compose-up compose-down backup restore verify-restore check-files check

dev-server:
	cd server && env -u MIGRATION_DATABASE_DSN -u MIGRATION_DB_PASSWORD -u POSTGRES_PASSWORD \
		-u BACKUP_DATABASE_DSN -u RESTORE_DATABASE_DSN -u VERIFY_ADMIN_DSN \
		go run ./cmd/api -config "$(CONFIG)"

dev-web:
	cd frontend && npm run dev

test:
	cd server && go test ./...

test-race:
	cd server && go test -race ./...

lint:
	cd server && go vet ./...
	cd frontend && npm run typecheck && npm run lint

migrate-up:
	go -C server run ./cmd/migrate

compose-up:
	docker compose -p keel-single --profile full up -d

compose-down:
	docker compose -p keel-single --profile full down

backup:
	./deploy/backup-postgres.sh

restore:
	./deploy/restore-postgres.sh "$(FILE)"

verify-restore:
	./deploy/verify-restore.sh "$(FILE)"

check-files:
	./deploy/check-file-consistency.sh

check:
	go -C server run ./cmd/check
