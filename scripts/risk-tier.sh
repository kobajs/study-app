#!/usr/bin/env bash
# Reads changed file paths on stdin (one per line) and prints the change's risk tier,
# decided by its riskiest path:
#   human  - migrations, auth, the composition root, CI/deploy/tooling, dependencies,
#            agent configuration (.claude/, CLAUDE.md files)
#   claude - any other code
#   auto   - only docs, catalog content, or tests
# The reviewer agent judges content; this script is the deterministic floor that
# scripts/risk-gate.sh and .github/workflows/risk-gate.yml enforce.
set -euo pipefail

tier_of() {
  case "$1" in
    backend/db/migrations/*|backend/internal/auth/*|backend/internal/httpapi/auth.go|backend/internal/httpapi/quota.go|backend/cmd/*) echo human ;;
    .github/*|.claude/*|CLAUDE.md|*/CLAUDE.md|.worktreeinclude|Makefile|scripts/*|mise.toml|docker-compose.yml) echo human ;;
    backend/Dockerfile|frontend/wrangler.jsonc|frontend/vite.config.ts|backend/go.mod|backend/go.sum|backend/tools/*|frontend/package.json|frontend/package-lock.json) echo human ;;
    *_test.go|*.test.ts|*.test.tsx) echo auto ;;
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
