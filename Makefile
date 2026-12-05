SHELL := /bin/bash
-include .env
export

GOTOOL := go tool -modfile=$(CURDIR)/backend/tools/go.mod
GOOSE := cd backend && $(GOTOOL) goose -dir db/migrations postgres "$(DATABASE_URL)"

.PHONY: db migrate migrate-down migrate-status migration gen dev dev-api dev-web build test \
	check check-api check-gen check-backend check-frontend lint fmt

db: ## sobe o Postgres local
	@docker compose up -d --wait db >/dev/null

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

dev: ## API com hot reload + Vite com proxy de /api
	@trap 'kill 0' EXIT; $(MAKE) dev-api & $(MAKE) dev-web & wait

dev-api:
	cd backend && $(GOTOOL) air

dev-web:
	cd frontend && npm run dev

build: ## binário da API e bundle do front
	cd backend && go build -o bin/api ./cmd/api
	cd frontend && npm run build

test: ## testes Go (unit + integração) e Vitest
	$(if $(CI),,@$(MAKE) --no-print-directory db)
	cd backend && REQUIRE_TEST_DB=1 go test -race -count=1 ./...
	cd frontend && npm run test

fmt: ## formata o Go (gofumpt + goimports)
	cd backend && $(GOTOOL) golangci-lint fmt ./...

lint: ## golangci-lint + oxlint + redocly
	cd backend && $(GOTOOL) golangci-lint run ./...
	cd frontend && npm run lint
	cd frontend && npm run lint:api

# ---------- verificação completa: rode depois de cada mudança ----------

check: check-api check-gen check-backend check-frontend ## tudo: spec, código gerado, lint, typecheck, testes, build
	@echo "✅ all checks passed"

check-api: ## lint do OpenAPI (Redocly, recommended-strict)
	cd frontend && npm run lint:api

check-gen: ## código gerado (sqlc, oapi-codegen, stubs, openapi-typescript) em dia
	scripts/gen-check.sh

check-backend: ## golangci-lint, testes com -race (Postgres obrigatório), build
	cd backend && $(GOTOOL) golangci-lint run ./...
	$(if $(CI),,@$(MAKE) --no-print-directory db)
	cd backend && REQUIRE_TEST_DB=1 go test -race -count=1 ./...
	cd backend && go build -o /dev/null ./cmd/api

check-frontend: ## oxlint, typecheck, Vitest, build
	cd frontend && npm run lint
	cd frontend && npm run typecheck
	cd frontend && npm run test
	cd frontend && npm run build
