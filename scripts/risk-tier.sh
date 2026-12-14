#!/usr/bin/env bash
# Reads changed file paths on stdin (one per line; give both names of a rename) and
# prints the change's risk tier, decided by its riskiest path:
#   human  - migrations and their embedding, auth and the user gate, the composition
#            root, the safety-net tests, CI/deploy/build/lint/codegen config,
#            dependencies, and agent configuration (.claude/, CLAUDE files, docs/agents)
#   claude - any other code, the API spec, docs/design.md
#   auto   - only docs, catalog content (not its scripts), or frontend tests
# Go tests are `claude`: a _test.go file runs inside its package and can switch off
# that package's other tests (shared vars, init, os.Exit), safety nets included.
# Matching is case-insensitive. The reviewer agent judges content; this script is the
# deterministic floor that .github/workflows/risk-gate.yml enforces from main.
set -euo pipefail
shopt -s nocasematch

tier_of() {
  case "$1" in
    # Migrations, auth, the user gate, the composition root, Neon Auth.
    backend/db/migrations/*|backend/db/embed.go|backend/internal/auth/*|backend/cmd/*|neon/*) echo human ;;
    backend/internal/httpapi/auth.go|backend/internal/httpapi/users.go|backend/internal/httpapi/quota.go|backend/internal/httpapi/server.go|frontend/src/auth/*) echo human ;;
    # Tests that guard every other PR: isolation, migrations, the integration harness.
    backend/internal/httpapi/users_test.go|backend/internal/httpapi/main_test.go|backend/db/migrations_test.go|backend/internal/testdb/*) echo human ;;
    # CI, deploy, build, codegen, lint, tooling, dependencies, repo config.
    .github/*|makefile|gnumakefile|scripts/*|mise.toml|docker-compose.yml|.gitignore|*/.gitignore|.gitattributes|.env.example|*/.env.example) echo human ;;
    backend/dockerfile|backend/.dockerignore|backend/go.mod|backend/go.sum|backend/tools/*|backend/scripts/*|backend/sqlc.yaml|backend/.golangci.yml|backend/.air.toml|backend/internal/httpapi/oapi-codegen.yaml) echo human ;;
    frontend/wrangler.jsonc|frontend/vite.config.ts|frontend/package.json|frontend/package-lock.json|frontend/tsconfig*.json|frontend/.oxlintrc.json|frontend/pwa-assets.config.ts|api/redocly.yaml|api/.redocly.lint-ignore.yaml) echo human ;;
    package.json|package-lock.json|*.lock) echo human ;;
    # Agent configuration and the agents' rules.
    .claude/*|*/.claude/*|*claude*.md|agents.md|*/agents.md|.worktreeinclude|.mcp.json|docs/agents/*) echo human ;;
    # The design is every agent's rulebook; catalog scripts run on machines.
    docs/design.md|catalog/*.py|catalog/*.sh) echo claude ;;
    *_test.go) echo claude ;;
    *.test.ts|*.test.tsx) echo auto ;;
    *.md|docs/*|catalog/*) echo auto ;;
    *) echo claude ;;
  esac
}

tier=none
while IFS= read -r path; do
  [ -n "$path" ] || continue
  case "$(tier_of "$path")" in
    human) tier=human ;;
    claude) [ "$tier" = human ] || tier=claude ;;
    auto) [ "$tier" = none ] && tier=auto ;;
  esac
done
[ "$tier" = none ] && tier=auto
echo "$tier"
