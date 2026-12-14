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
  local want=$1 changed=$2 labels=$3 auto=$4
  if CHANGED="$changed" LABELS="$labels" AUTO_MERGE="$auto" ./risk-gate.sh >/dev/null 2>&1; then got=pass; else got=fail; fi
  if [ "$got" != "$want" ]; then echo "FAIL gate: got $got, want $want (changed=[$changed] labels=[$labels] auto=$auto)"; fails=$((fails + 1)); fi
}

expect_tier auto   README.md docs/design.md catalog/build.py
expect_tier auto   backend/internal/httpapi/study_test.go frontend/src/due.test.ts
expect_tier auto   # nothing changed
expect_tier claude docs/design.md frontend/src/features/study/StudyScreen.tsx
expect_tier claude backend/internal/httpapi/study.go backend/db/queries/lessons.sql api/openapi.yaml
expect_tier human  backend/internal/httpapi/study.go backend/db/migrations/0005_x.sql
expect_tier human  backend/internal/auth/auth.go
expect_tier human  frontend/CLAUDE.md
expect_tier human  .claude/skills/ship-ticket/SKILL.md
expect_tier human  .github/workflows/ci.yml
expect_tier human  frontend/package-lock.json
expect_tier human  docs/design.md Makefile

expect_gate pass "docs/design.md"                     "risk:auto"   true
expect_gate pass "backend/internal/httpapi/study.go"  "risk:claude" false
expect_gate pass "backend/internal/httpapi/study.go"  "risk:human"  false
expect_gate pass "backend/internal/httpapi/study.go"  ""            false
expect_gate fail "backend/internal/httpapi/study.go"  "risk:auto"   false
expect_gate fail "backend/internal/httpapi/study.go"  "risk:claude" true
expect_gate fail "backend/db/migrations/0005_x.sql"   "risk:claude" false
expect_gate fail "docs/a.md
backend/db/migrations/0005_x.sql"                     "risk:auto"   true

if [ "$fails" = 0 ]; then echo "risk gate tests passed"; else exit 1; fi
