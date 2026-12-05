# Study App — contexto para o Claude Code

App pessoal de estudo (um usuário só). O usuário abre o app no tempo livre e ele decide **o que** estudar e **onde**, puxando de uma pool de conteúdos curada. O foco é estudo em geral; preparação para entrevista é consequência.

O design completo e as decisões estão em `docs/design.md`. Leia antes de implementar qualquer feature.

## Stack
- **Backend:** Go, `chi` ou `net/http`, `sqlc`, `goose` (migrations), `go-fsrs` (open-spaced-repetition), Postgres
- **Frontend:** React + Vite + TanStack Query, PWA (`vite-plugin-pwa`)
- **Contrato:** `api/openapi.yaml` é a fonte de verdade → `oapi-codegen` (strict server) no Go, `openapi-typescript` + `openapi-fetch` no front
- **IA:** API de LLM com saída estruturada (JSON schema) para gerar e corrigir perguntas
- **Hospedagem:** front no Cloudflare Pages, backend + Postgres no Railway, com deploys independentes (watch paths)

## Estrutura (monorepo)
```
api/openapi.yaml
backend/{cmd/api, internal/{httpapi,lesson,review,mastery,graph,ai,store}, db/{migrations,queries}, sqlc.yaml, Dockerfile}
frontend/src/{api, features/{lesson,review,catalog}}
docker-compose.yml   Makefile   .github/workflows/{backend,frontend}.yml
```

## Convenções
- API versionada em `/api/v1`. Mudança que quebra compatibilidade vira `/api/v2`; adicionar campo não quebra (o PWA pode rodar uma versão antiga do cache).
- SQL puro com `sqlc`, sem ORM. Grafo com `WITH RECURSIVE`.
- Tudo que a IA gera nasce `suggested` e só vira `active` depois de aprovado pelo usuário.
- Pesos e parâmetros do algoritmo de seleção ficam na tabela `settings`, nunca hardcoded.
- Identificadores em inglês; o usuário conversa em português.

## Escopo atual: v0 (MVP)
CRUD de áreas/conceitos/dependências/recursos → lição (seleção por categoria + tempo opcional) → "concluí" + 1–2 perguntas `recall` em select → FSRS por conceito + estágios + fronteira → review só com select → perguntas geradas por IA (pendentes de aprovação) → PWA.

Fora do v0: flashcards, texto livre com rubrica, recomendações, modo maratona, calibração de tempo (v1); descoberta de conceitos por IA, visualização do grafo, ingestão de URL (v2).

## Comandos
Versões fixadas em `mise.toml` (Go 1.27, Node 26). Ferramentas Go (sqlc, goose, oapi-codegen, air) ficam em `backend/tools/go.mod` e rodam com `go tool -modfile=tools/go.mod …`, sem instalação global.
- `cp .env.example .env` — config local (Postgres na porta **5433** do host; a 5432 é usada por outro projeto)
- `make db` — Postgres local (docker compose)
- `make migrate` / `make migrate-down` / `make migration name=…` — goose
- `make gen` — sqlc + oapi-codegen + openapi-typescript (tipos usados por `openapi-fetch` e pelos hooks `$api` do `openapi-react-query`, em `frontend/src/api/client.ts`; rodar após mudar `api/openapi.yaml` ou `backend/db/`)
- `make dev` — air (Go) + vite com proxy de `/api`
- `make test` / `make build`

Rotas ainda não implementadas caem nos stubs de `backend/internal/httpapi/stubs.go` (501). Ao implementar uma rota, defina o método em `Server` e apague o stub.
Em produção a API roda as migrations no start (`MIGRATE_ON_START=true`, migrations embutidas via `backend/db/embed.go`).
