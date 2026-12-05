# Study App

A personal study app for a single user. Open it in your free time, say how you want to study (video, reading or practice, optionally with a time budget), and it decides **what** to study next from a curated pool of material — respecting prerequisites, mixing subjects, and scheduling reviews with spaced repetition (FSRS).

The full design and its decisions live in [`docs/design.md`](docs/design.md).

## How it works

- **Catalog** — areas, concepts, dependencies between concepts (`hard` / `soft`) and resources (videos, readings, practice) for each concept.
- **Lesson** — the app picks an unlocked concept from the frontier and hands you one resource in the category you asked for. When you're done, 1–2 quick questions about the concept move it into review.
- **Review** — a shuffled queue of due concepts, one select question each. Answers feed a per-concept FSRS scheduler that drives the concept's stage:
  `locked → available → learning → firm → mastered → done`
- **AI questions** — an LLM (Claude by default, or a local Ollama model) generates select questions with structured output. They start as `suggested` and only become `active` once you approve them in the catalog.
- **PWA** — installable on the phone, so it works as a "what do I study now?" button.

New lessons are blocked while the review queue is over a limit; that limit and the other selection weights live in the `settings` table.

## Stack

| Layer | Tech |
|---|---|
| Backend | Go (`net/http`), `pgx`, `sqlc`, `goose`, `go-fsrs`, Postgres |
| Frontend | React, Vite, TanStack Query, `vite-plugin-pwa` |
| Contract | [`api/openapi.yaml`](api/openapi.yaml) → `oapi-codegen` (Go strict server) and `openapi-typescript` + `openapi-fetch` + `openapi-react-query` (frontend) |
| AI | Claude API or Ollama, with JSON-schema structured output |
| Hosting | Frontend on Cloudflare Pages; backend + Postgres on Railway |

```
api/openapi.yaml          API contract (source of truth), served under /api/v1
backend/
  cmd/api                 entry point
  internal/               httpapi, lesson, mastery, settings, ai, store, testdb
  db/{migrations,queries} goose migrations and sqlc queries
frontend/src/
  api/                    generated types + typed client
  features/               lesson, review, quiz, catalog
docs/design.md            design and decisions
```

## Getting started

Requirements: [mise](https://mise.jdx.dev) (pins Go and Node in `mise.toml`) and Docker. Go tools (sqlc, goose, oapi-codegen, air, golangci-lint) run through `go tool` from `backend/tools/go.mod`, so there is nothing else to install globally.

```bash
mise install
```

```bash
cp .env.example .env
```

```bash
cd frontend && npm install
```

```bash
make db
```

```bash
make migrate
```

```bash
make dev
```

`make dev` runs the API with hot reload (air) and Vite, which proxies `/api` to the backend. Local Postgres listens on host port **5433**.

### Configuration

Set in `.env` (see [`.env.example`](.env.example)):

| Variable | Purpose |
|---|---|
| `DATABASE_URL` | Postgres connection string |
| `PORT` | API port (default `8080`) |
| `CORS_ORIGINS` | Allowed origins in production, comma-separated |
| `MIGRATE_ON_START` | `true` to run the embedded migrations when the API starts (used in production) |
| `AI_PROVIDER` | `claude` (default) or `ollama` |
| `ANTHROPIC_API_KEY`, `AI_MODEL` | Claude credentials and model (defaults to `claude-opus-5-5`) |
| `OLLAMA_URL`, `OLLAMA_MODEL` | Local Ollama server and an already-pulled model |

The frontend reads `VITE_API_BASE_URL` at build time when the API is on another origin.

## Development

| Command | What it does |
|---|---|
| `make gen` | Regenerate sqlc, oapi-codegen, route stubs and the TypeScript schema (after changing `api/openapi.yaml` or `backend/db/`) |
| `make migration name=…` | Create a new goose migration |
| `make migrate` / `make migrate-down` | Apply / roll back migrations |
| `make test` | Go tests (unit + integration against Postgres) and Vitest |
| `make lint` / `make fmt` | Linters / Go formatting |
| `make build` | API binary and frontend bundle |
| `make check` | Full verification: OpenAPI lint, generated code up to date, Go lint + tests + build, frontend lint + typecheck + tests + build |

Routes defined in the spec but not implemented yet return `501` from generated stubs; to implement one, add the method on `Server` and run `make gen`.

Run `make check` before every commit. CI ([`.github/workflows`](.github/workflows)) runs the same targets.

## CI, AI review and auto-merge

- [`ci.yml`](.github/workflows/ci.yml) runs the backend and frontend checks in parallel, each only when its paths change. Its `ci-ok` job always runs and is the one required CI check.
- [`ai-review.yml`](.github/workflows/ai-review.yml) waits for `ci-ok`, has Claude review the PR (inline comments plus one summary comment), and reports an `ai-review` status: `merge`, `changes_requested` or `needs_human`. On `merge` it squash-merges the reviewed commit.
- It reviews only PRs that the repository owner opens from a branch of this repository. It never auto-merges a PR that changes `.github/`, `.claude/` or `CLAUDE.md`, or one labelled `no-automerge`: merge those yourself.
- The workflow runs from `main`'s copy (`pull_request_target`), so a PR cannot change its own review.

One-time setup:

1. `claude setup-token`, then add the token as the `CLAUDE_CODE_OAUTH_TOKEN` Actions secret.
2. Repository settings: allow auto-merge and delete head branches automatically.
3. Create the `no-automerge` label.
4. Protect `main`: require the `ci-ok` and `ai-review` checks (admins may bypass, for manual merges).

## Roadmap

- **v0 (current)** — catalog CRUD, lessons, post-lesson questions, per-concept FSRS and stages, review with select questions, AI-generated questions, PWA.
- **v1** — flashcards, free-text answers graded against a rubric, alternative-resource recommendations, marathon mode, time calibration.
- **v2** — AI concept discovery, graph visualization, URL ingestion.
