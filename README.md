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
| Hosting | Frontend on Cloudflare Workers; API on Fly.io (Singapore); Postgres + auth on Neon (Singapore). See [design §10](docs/design.md#10-infra-and-deploy) |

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
| `DATABASE_URL` | Postgres connection string (on Neon, the pooled one) |
| `DATABASE_URL_UNPOOLED` | Optional (production): direct, non-pooled connection string for `MIGRATE_ON_START`. It must reach the same database as `DATABASE_URL`, or the API refuses to start. `make migrate` always uses `DATABASE_URL` |
| `PORT` | API port (default `8080`) |
| `CORS_ORIGINS` | Allowed origins in production, comma-separated |
| `MIGRATE_ON_START` | `true` to run the embedded migrations when the API starts (used in production) |
| `AI_PROVIDER` | `claude` (default) or `ollama` |
| `ANTHROPIC_API_KEY`, `AI_MODEL` | Claude credentials and model (defaults to `claude-opus-5-5`) |
| `OLLAMA_URL`, `OLLAMA_MODEL` | Local Ollama server and an already-pulled model |
| `NEON_AUTH_BASE_URL` | Neon Auth URL of the branch. When set, every route but `/health` needs a Neon Auth JWT, and `/api/auth/*` proxies to it. Everyone signs in as `pending` and gets `403` (except `GET /me`) until an admin activates them; the first admin is promoted by hand (see [Users](#users)) |
| `NEON_AUTH_JWKS_URL` | Optional; defaults to `NEON_AUTH_BASE_URL` + `/.well-known/jwks.json` |
| `AUTH_DISABLED` | `true` runs the API without auth. The Makefile defaults it to `true` for local runs; without it and without `NEON_AUTH_BASE_URL` the API refuses to start |

The frontend reads, at build time, `VITE_API_BASE_URL` when the API is on another origin and `VITE_AUTH_ENABLED=true` to require sign-in (leave it empty when the API runs with `AUTH_DISABLED=true`). See [`frontend/.env.example`](frontend/.env.example).

### Neon

The Neon project config (`neon.ts`, the gitignored `.neon` link and the `@neon/config` dependencies) lives in [`neon/`](neon/). Run `neon` commands from there:

```bash
cd neon && npm ci && neon config plan
```

`neon env pull`, `neon deploy`, `neon link` and `neon checkout` write the branch's variables into an existing `.env` next to `.neon`, else `.env.local`. Run from `neon/`, they land in the gitignored `neon/.env.local` and never touch the root `.env`, whose `DATABASE_URL` `make check` (throwaway test databases) and `make migrate` use. Never point the root `.env` at a Neon production branch.

### Neon Auth

Sign-in is Google only, through Neon Auth (Managed Better Auth) and `@neon/auth`; email and password is turned off on the branch (`neon neon-auth config email-password update --enabled=false`). The browser never calls Neon's domain: the API proxies `/api/auth/*` to `NEON_AUTH_BASE_URL`, so the session cookies are first-party to the API's site and survive in browsers that block third-party cookies (Safari), as long as the app and API share a site (one origin, or `app.` and `api.` of one domain; `*.workers.dev` and `*.fly.dev` are different sites, which is why the production Worker forwards `/api/*` to the API, see [design §10](docs/design.md#10-infra-and-deploy)). The proxy keeps the browser's `Origin` for Neon's trusted-domain check, drops Neon's CORS headers and strips any cookie `Domain`. The browser sends the JWT it gets as `Authorization: Bearer` to the API, which verifies it against the branch's JWKS (EdDSA; `iss` and `aud` are the origin of the Auth URL) and requires a Google-verified `email`. The token's `sub` is the user's id in the API's `users` table, created on their first request ([design §12](docs/design.md#12-users-auth-and-ownership)). The branch uses Neon's shared Google credentials, which are for development (the consent screen shows Neon's branding); for production, create a Google OAuth client and add it with `neon neon-auth oauth-provider update`. Localhost origins are trusted by default; add the production frontend origin with `neon neon-auth domain add https://<frontend-origin>`. `CORS_ORIGINS` is only needed when the app and the API are on different origins (e.g. `app.` and `api.` of a domain); requests then carry credentials. With the Worker forwarding `/api/*` there is one origin and it stays empty.

### Users

Every user has their own catalog and progress; nothing is shared. New users wait in `pending` until the admin activates them from the app's Users screen (`PATCH /api/v1/admin/users/{id}`).

**The first admin** (once per database, e.g. production, or a local one with sign-in on): sign in once, so the app shows "Waiting for access", then promote yourself and reload. [`scripts/promote-admin.sh`](scripts/promote-admin.sh) runs the update below (with the host's `psql`, or the one in the Postgres image):

```bash
make promote-admin email=<your Google address>                            # local database, from .env
DATABASE_URL='<neon url>' scripts/promote-admin.sh <your Google address>  # production
```

```sql
UPDATE users SET role = 'admin', status = 'active' WHERE lower(email) = lower('<your Google address>');
```

The Neon console's SQL editor works too, with the same update. With `AUTH_DISABLED=true` the API acts as the fixed user `local` (active admin), which also owns every row that existed before multi-user (migration `0004`).

**After the first deploy:** sign in and promote yourself as above, then move `local`'s rows to the admin's id (shown by `GET /api/v1/me`) in one transaction. The foreign keys cascade the change to every child table, and the moved track (the oldest) becomes the admin's first track, where new areas go:

```sql
BEGIN;
SET CONSTRAINTS ALL DEFERRED;
UPDATE tracks SET user_id = '<admin id>' WHERE user_id = 'local';
UPDATE resources SET user_id = '<admin id>' WHERE user_id = 'local';
UPDATE study_sessions SET user_id = '<admin id>' WHERE user_id = 'local';
UPDATE concept_mastery SET user_id = '<admin id>' WHERE user_id = 'local';
-- local starts over with a track, as a new user would (new areas go in the first track).
INSERT INTO tracks (user_id, name) VALUES ('local', 'My catalog');
COMMIT;
```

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

## CI, review and merging

- [`ci.yml`](.github/workflows/ci.yml) runs the backend and frontend checks in parallel, each only when its paths change. Its `ci-ok` job always runs and is the one check the `main` ruleset requires. Nobody can bypass it.
- The `main` ruleset also requests a Copilot code review on every push to a PR, and blocks merging on code quality findings of severity error. Merges are squash-only.
- Every PR is merged by a person. PRs opened by Claude carry a `risk:auto`, `risk:claude` or `risk:human` label from the `reviewer` agent, which says how closely to review them.

## Working with Claude Code

Features and bugs go from idea to merged PR through skills, mostly from the [`mattpocock-skills`](https://github.com/mattpocock/skills) plugin. [`docs/agents/workflow.md`](docs/agents/workflow.md) has the details.

1. `/grill-with-docs`: an interview until the feature is clear. Decisions go into [`docs/design.md`](docs/design.md). Work too foggy for one spec starts with `/wayfinder`.
2. `/to-spec`, then `/to-tickets`: a spec issue, split into vertical-slice issues with native "blocked by" links. Bugs go through `/triage` instead, which reproduces them before they reach an agent.
3. `/run-frontier <spec issue>`: runs one Claude Code session per unblocked ticket, each in its own worktree and running `/ship-ticket`, one at a time for now.
4. `/ship-ticket <issue>`, in each session:
   - It plans when the ticket needs it, then implements test-first (a failing regression test first for a bug) and passes `make check`. A Stop hook re-runs `make check` when a turn ends and sends failures back, up to 3 tries on the same code.
   - It checks each acceptance criterion in the running app.
   - It runs the read-only [`reviewer`](.claude/agents/reviewer.md) agent.
   - It opens a PR labelled with its risk tier, with the evidence per criterion, for you to review and merge, and then follows up on CI and review comments.
5. When your review catches what the agents missed, label the PR `human-caught` and run `/retro` on it. A risk tier is a candidate for auto-merge, which only you turn on, once its last 10 merged PRs have none.

## Roadmap

- **v0 (current)** — catalog CRUD, lessons, post-lesson questions, per-concept FSRS and stages, review with select questions, AI-generated questions, PWA.
- **v1** — flashcards, free-text answers graded against a rubric, alternative-resource recommendations, marathon mode, time calibration.
- **v2** — AI concept discovery, graph visualization, URL ingestion.
