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

## Comandos (a criar)
- `docker compose up -d` — Postgres local
- `make migrate` — goose up
- `make gen` — sqlc + oapi-codegen + openapi-typescript
- `make dev` — air (Go) + vite com proxy de `/api`
