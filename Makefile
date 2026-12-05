SHELL := /bin/bash
-include .env
export

GOTOOL := go tool -modfile=$(CURDIR)/backend/tools/go.mod
GOOSE := cd backend && $(GOTOOL) goose -dir db/migrations postgres "$(DATABASE_URL)"

.PHONY: db migrate migrate-down migrate-status migration gen gen-check dev dev-api dev-web build test

db: ## sobe o Postgres local
	docker compose up -d --wait db

migrate: ## goose up
	$(GOOSE) up

migrate-down:
	$(GOOSE) down

migrate-status:
	$(GOOSE) status

migration: ## make migration name=add_flashcards
	cd backend && $(GOTOOL) goose -dir db/migrations create $(name) sql

gen: ## sqlc + oapi-codegen + openapi-typescript
	cd backend && $(GOTOOL) sqlc generate
	cd backend && go generate ./internal/httpapi/...
	backend/scripts/stubs.sh
	cd frontend && npm run gen

gen-check: gen ## falha se o código gerado estiver desatualizado
	git diff --exit-code -- backend/internal/store backend/internal/httpapi/api.gen.go frontend/src/api/schema.d.ts

dev: ## API com hot reload + Vite com proxy de /api
	@trap 'kill 0' EXIT; $(MAKE) dev-api & $(MAKE) dev-web & wait

dev-api:
	cd backend && $(GOTOOL) air

dev-web:
	cd frontend && npm run dev

build:
	cd backend && go build -o bin/api ./cmd/api
	cd frontend && npm run build

test:
	cd backend && go test ./...
