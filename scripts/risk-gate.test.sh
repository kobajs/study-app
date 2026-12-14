#!/usr/bin/env bash
# Tests for risk-tier.sh and risk-gate.sh. Run by `make check-scripts`.
set -uo pipefail
cd "$(dirname "$0")"
fails=0

tier() { printf '%s\n' "$@" | ./risk-tier.sh; }
expect_tier() {
  local want=$1; shift
  local got; got=$(tier "$@")
  if [ "$got" != "$want" ]; then echo "FAIL tier: got $got, want $want for: $*"; fails=$((fails + 1)); fi
}
expect_gate() {
  local want=$1 changed=$2 removed=$3 labels=$4
  if CHANGED="$changed" REMOVED="$removed" LABELS="$labels" ./risk-gate.sh >/dev/null 2>&1; then got=pass; else got=fail; fi
  if [ "$got" != "$want" ]; then echo "FAIL gate: got $got, want $want (changed=[$changed] removed=[$removed] labels=[$labels])"; fails=$((fails + 1)); fi
}

# auto: docs, catalog content, ordinary tests
expect_tier auto   README.md docs/notes.md catalog/interview-prep.json
expect_tier auto   frontend/src/due.test.ts frontend/src/features/study/cards.test.ts
expect_tier claude backend/internal/httpapi/study_test.go   # Go tests share their package
expect_tier auto   # nothing changed
# claude: other code, the spec, the design doc, catalog scripts
expect_tier claude docs/notes.md frontend/src/features/study/StudyScreen.tsx
expect_tier claude backend/internal/httpapi/study.go backend/db/queries/lessons.sql api/openapi.yaml
expect_tier claude docs/design.md
expect_tier claude catalog/build.py
# human: migrations, auth, gate, safety-net tests, config, deps, agent config
expect_tier human  backend/internal/httpapi/study.go backend/db/migrations/0005_x.sql
expect_tier human  backend/internal/auth/auth.go
expect_tier human  backend/db/embed.go
expect_tier human  backend/internal/httpapi/users.go
expect_tier human  frontend/src/auth/gate.ts
expect_tier human  backend/internal/httpapi/users_test.go
expect_tier human  backend/internal/httpapi/main_test.go
expect_tier human  backend/db/migrations_test.go
expect_tier human  frontend/CLAUDE.md
expect_tier human  CLAUDE.local.md
expect_tier human  docs/agents/triage-labels.md
expect_tier human  .claude/skills/ship-ticket/SKILL.md
expect_tier human  .github/workflows/ci.yml
expect_tier human  frontend/package-lock.json
expect_tier human  backend/sqlc.yaml
expect_tier human  api/.redocly.lint-ignore.yaml
expect_tier human  docs/notes.md Makefile
expect_tier human  GNUmakefile
expect_tier human  Backend/DB/Migrations/0005_x.sql   # case doesn't dodge a rule
# a rename lists both names: moving a guarded file out of its folder stays human
expect_tier human  scripts/risk-gate.sh docs/risk-gate.sh
expect_tier human  backend/db/migrations/0004_users.sql docs/0004_users.sql

expect_gate pass "docs/notes.md"                      ""  "risk:auto"
expect_gate pass "docs/notes.md
frontend/src/due.test.ts"                             ""  ""
expect_gate fail "backend/internal/httpapi/study.go"  ""  "risk:claude"   # needs a person
expect_gate fail "backend/internal/httpapi/study.go"  ""  "risk:human"
expect_gate fail "backend/internal/httpapi/study.go"  ""  "risk:auto"     # label too low, too
expect_gate fail "docs/a.md
backend/db/migrations/0005_x.sql"                     ""  "risk:auto"
expect_gate fail "frontend/src/due.test.ts"           "frontend/src/due.test.ts" "risk:auto"   # a deleted test
expect_gate fail "frontend/src/due.test.ts
docs/due.test.ts.md"                                  "frontend/src/due.test.ts" "risk:auto"   # a test renamed away counts as deleted
expect_gate fail "docs/notes.md"                      ""  "risk:typo"     # an unknown tier label fails
expect_gate pass "docs/notes.md"                      ""  "risk:human"    # a higher label is fine

if [ "$fails" = 0 ]; then echo "risk gate tests passed"; else exit 1; fi
