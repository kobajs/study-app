SHELL := /bin/bash
-include .env
# Local runs skip Neon Auth unless .env sets NEON_AUTH_BASE_URL; production has no default.
AUTH_DISABLED ?= true
export

GOTOOL := go tool -modfile=$(CURDIR)/backend/tools/go.mod
GOOSE := cd backend && $(GOTOOL) goose -dir db/migrations postgres "$(DATABASE_URL)"

.PHONY: db migrate migrate-down migrate-status migration promote-admin gen dev dev-api dev-web build test \
	check check-api check-gen check-backend check-frontend lint fmt

# Host port of the local Postgres, from DATABASE_URL (5433 by default).
DB_PORT := $(shell echo '$(DATABASE_URL)' | sed -nE 's|.*@[^:/]*:([0-9]+)/.*|\1|p')
DB_PORT := $(if $(DB_PORT),$(DB_PORT),5433)

db: ## start local Postgres; reuses one already listening on DB_PORT (e.g. another worktree's)
	@if nc -z localhost $(DB_PORT) 2>/dev/null; then echo "Postgres already listening on :$(DB_PORT), reusing it"; \
	else docker compose up -d --wait db >/dev/null; fi

migrate: ## goose up
	$(GOOSE) up

migrate-down:
	$(GOOSE) down

migrate-status:
	$(GOOSE) status

promote-admin: ## make promote-admin email=you@gmail.com: a user who signed in becomes an active admin
	scripts/promote-admin.sh '$(email)'

migration: ## make migration name=add_flashcards
	cd backend && $(GOTOOL) goose -dir db/migrations create $(name) sql

gen: ## sqlc + oapi-codegen + openapi-typescript
	cd backend && $(GOTOOL) sqlc generate
	cd backend && go generate ./internal/httpapi/...
	backend/scripts/stubs.sh
	cd frontend && npm run gen

dev: ## API with hot reload + Vite proxying /api
	@trap 'kill 0' EXIT; $(MAKE) dev-api & $(MAKE) dev-web & wait

dev-api:
	cd backend && $(GOTOOL) air

dev-web:
	cd frontend && npm run dev

build: ## API binary and frontend bundle
	cd backend && go build -o bin/api ./cmd/api
	cd frontend && npm run build

test: ## Go tests (unit + integration) and Vitest
	$(if $(CI),,@$(MAKE) --no-print-directory db)
	cd backend && REQUIRE_TEST_DB=1 go test -race -count=1 ./...
	cd frontend && npm run test

fmt: ## format Go (gofumpt + goimports)
	cd backend && $(GOTOOL) golangci-lint fmt ./...

lint: ## golangci-lint + oxlint + redocly
	cd backend && $(GOTOOL) golangci-lint run ./...
	cd frontend && npm run lint
	cd frontend && npm run lint:api

# ---------- full verification: run after every change ----------

check: check-api check-gen check-backend check-frontend ## everything: spec, generated code, lint, typecheck, tests, build
	@echo "✅ all checks passed"

check-api: ## OpenAPI lint (Redocly, recommended-strict)
	cd frontend && npm run lint:api

check-gen: ## generated code (sqlc, oapi-codegen, stubs, openapi-typescript) is up to date
	scripts/gen-check.sh

check-backend: ## golangci-lint, tests with -race (Postgres required), build
	cd backend && $(GOTOOL) golangci-lint run ./...
	$(if $(CI),,@$(MAKE) --no-print-directory db)
	cd backend && REQUIRE_TEST_DB=1 go test -race -count=1 ./...
	cd backend && go build -o /dev/null ./cmd/api

check-frontend: ## oxlint, typecheck, Vitest, build
	cd frontend && npm run lint
	cd frontend && npm run typecheck
	cd frontend && npm run test
	cd frontend && npm run build
