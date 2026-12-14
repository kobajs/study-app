# Study App — context for Claude Code

Study app with several users, each with their own private catalog (`docs/design.md` §12): every query filters by the caller's `user_id`, and `TestIsolation` walks every route in the spec as a second user, so a new route needs a row there. The user opens it in their free time and the app decides **what** to study and **where**, drawing from a curated pool of material. The focus is studying in general; interview prep is a by-product.

The full design and its decisions are in `docs/design.md`. Read it before implementing any feature.

## Language
Everything is in English: conversation with the user, code comments, identifiers, commit messages, docs, OpenAPI descriptions, API error messages and the app's UI text.

## Stack
- **Backend:** Go (`net/http` ServeMux), `pgx`, `sqlc`, `goose` (migrations), `go-fsrs` (open-spaced-repetition), Postgres
- **Frontend:** React + Vite + TanStack Query, PWA (`vite-plugin-pwa`)
- **Contract:** `api/openapi.yaml` is the source of truth → `oapi-codegen` (strict server, request validation from the embedded spec) in Go; `openapi-typescript` + `openapi-fetch` + `openapi-react-query` (typed `$api` hooks) in the frontend
- **AI:** an LLM API with structured output (JSON schema) to generate and grade questions
- **Hosting:** frontend on Cloudflare Workers (static assets; the Worker forwards `/api/*` to the API, so the app has one origin), API on Fly.io (`sin`), Postgres + Neon Auth on Neon (Singapore), deployed independently (watch paths); see `docs/design.md` §10

## Layout (monorepo)
```
api/openapi.yaml
backend/    # Go API; rules in backend/CLAUDE.md
frontend/   # React PWA; rules in frontend/CLAUDE.md
docker-compose.yml   Makefile   scripts/   .github/workflows/ci.yml
catalog/{build.py, questions.py, interview-prep.json}   # study catalog for POST /catalog/import; edit build.py (concepts) or questions.py (review questions), then `python3 catalog/build.py`, which also writes the starter catalog (backend/internal/starter/starter.json, without hub.la links)
```

## Conventions
- The API is versioned under `/api/v1`. A breaking change becomes `/api/v2`; adding a field is not breaking (the PWA may run an older cached version).
- Everything the AI generates starts as `suggested` and only becomes `active` once the user approves it.
- Weights and parameters of the selection algorithm live in the `settings` table, never hardcoded.
- Area-specific rules (queries, routes, migrations, tests; API client, component logic) are in `backend/CLAUDE.md` and `frontend/CLAUDE.md`.

## Current scope: v0 (MVP)
CRUD for areas/concepts/dependencies/resources → lesson (pick by category + optional time) → "done" + 1–2 `recall` select questions → per-concept FSRS + stages + frontier → review with select questions only → AI-generated questions (pending approval) → PWA.

Out of v0: flashcards, free-text answers with a rubric, recommendations, marathon mode, time calibration (v1); AI concept discovery, graph visualization, URL ingestion (v2).

## Commands
Versions are pinned in `mise.toml` (Go 1.27, Node 26). Go tools (sqlc, goose, oapi-codegen, air, golangci-lint) live in `backend/tools/go.mod` and run via `go tool -modfile=tools/go.mod …`, with no global install.
- `cp .env.example .env` — local config (Postgres on host port **5433**; 5432 is taken by another project)
- `make db` — local Postgres (docker compose)
- `make migrate` / `make migrate-down` / `make migration name=…` — goose
- `make gen` — sqlc + oapi-codegen + stubs + openapi-typescript (run after changing `api/openapi.yaml` or `backend/db/`)
- `make dev` — air (Go) + Vite proxying `/api`
- `make check` — full verification (see below)
- `make test` / `make lint` / `make fmt` / `make build`
- `cd frontend && npm run icons` — regenerate the PWA icons (see `frontend/CLAUDE.md`)

## Workflow: verify, then commit
After every change (or batch of related changes), run **`make check`** (~20s). If it passes, **commit without asking**, on a feature branch (never directly on `main`). Do not push or open a PR without asking. If it fails, fix it first; never commit with a red check.

`make check` runs, in order:
1. `check-api`: Redocly (`recommended-strict`, config in `api/redocly.yaml`). Exceptions only in `api/.redocly.lint-ignore.yaml`, reviewed by hand.
2. `check-gen`: regenerates everything and fails if the generated code on disk was stale (`scripts/gen-check.sh`).
3. `check-backend`: golangci-lint (`backend/.golangci.yml`), `go test -race` with Postgres required (`REQUIRE_TEST_DB=1`; starts compose on its own), build.
4. `check-frontend`: oxlint, `tsc -b`, Vitest, `vite build`.

Tests: Go unit tests in the same package, Go integration tests over HTTP against a throwaway database, Vitest for pure frontend logic. Details in `backend/CLAUDE.md` and `frontend/CLAUDE.md`.

A Stop hook (`.claude/hooks/check-on-stop.sh`) runs `make check` when a turn ends with code that hasn't passed yet, either uncommitted or committed on a branch ahead of `main`, and sends the failure back so the work continues until it is green. It skips trees that already passed, `main` itself, and changes to Markdown or `.claude/` only. It gives up after 3 failed attempts on the same code. It can't tell your uncommitted work from Claude's: a red check on your own WIP will also hold the turn, so commit or stash WIP before handing the checkout to Claude.

## Review before a PR
Before proposing a push or PR, run the `reviewer` subagent (`.claude/agents/reviewer.md`) on the branch's diff and fix what it reports. Its report ends with a risk tier (`auto`, `claude`, `human`) for the change; put the tier and the reason in the PR description, and label the PR `risk:<tier>`.

## Feature pipeline
New work goes from idea to PR in this order. The first four are skills from the `mattpocock-skills` plugin.
1. `/grill-with-docs`: interview the user until the feature is clear. Durable decisions go into `docs/design.md`, not a separate ADR folder.
2. `prototype`, only when a screen flow or state model needs checking: a throwaway prototype, deleted afterwards.
3. `/to-spec`: the spec becomes a GitHub issue.
4. `/to-tickets`: the spec becomes vertical-slice issues (schema → API → UI → tests in each), with native "blocked by" links and the `ready-for-agent` label.
5. `/ship-ticket <issue>` (`.claude/skills/ship-ticket`): one unblocked ticket → branch, implementation (following Matt's installed `implement`), `make check`, `reviewer`, PR labelled with its risk tier; auto-merge only for `risk:auto`.
6. `/run-frontier <spec issue>` (`.claude/skills/run-frontier`): runs a spec's unblocked tickets in parallel, one session per ticket in its own worktree running `/ship-ticket`, at most 3 at a time. Re-run it to advance.

Worktrees get the `.env` files through `.worktreeinclude`; run `npm ci` in `frontend/` in a fresh one. All worktrees share one local Postgres (`make db` reuses the one already on the port): tests use throwaway databases, but `make migrate` and dev data are shared.

CI (`.github/workflows/`) runs the same targets, with Go/Node from `mise.toml`.

PRs: `ci.yml`'s `ci-ok` job is the main CI check (it always runs; skipped path-filtered jobs count as passed). `risk-gate.yml`'s `risk-gate` check passes only PRs into `main` whose changed paths are all `risk:auto` (`scripts/risk-tier.sh`; both names of a rename count, deleting a test is `human`), and fails a `risk:*` label that claims less than the paths. Every other PR shows "needs a person" and the user merges it with the ruleset bypass. It runs as `pull_request_target`, so the workflow and scripts come from `main`, never from the PR, and it never runs PR code. The `main` ruleset also requests a Copilot review; if one is posted, address it like any other review. Never merge a PR yourself: `risk:auto` PRs merge through GitHub auto-merge once the checks pass, everything else waits for the user. Fix what CI or the review reports and push again.

## Agent skills

### Issue tracker

Issues and specs live in this repo's GitHub Issues, with native sub-issues and "blocked by" links, via `gh`. See `docs/agents/issue-tracker.md`.

### Triage labels

The default five: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` at the root (created lazily), and decisions go into `docs/design.md` rather than ADR files. See `docs/agents/domain.md`.
