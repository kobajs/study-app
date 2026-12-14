#!/usr/bin/env bash
# Stop hook: when Claude ends a turn with uncommitted code changes, run `make check`.
# Red: exit 2 with the tail of the output, so Claude keeps working on it.
# Green: remember the tree so the same changes aren't checked again.
# Skips: a clean tree, changes to Markdown or .claude/ only, a tree that already passed,
# and gives up after MAX_FAILS red runs in one session (so a stuck loop ends).
set -uo pipefail

MAX_FAILS=3
input=$(cat)
session=$(printf '%s' "$input" | sed -n 's/.*"session_id" *: *"\([^"]*\)".*/\1/p')

cd "${CLAUDE_PROJECT_DIR:-$(pwd)}" || exit 0
git rev-parse --git-dir >/dev/null 2>&1 || exit 0

changed=$(git status --porcelain --untracked-files=all | cut -c4- | sed 's/.* -> //')
[ -z "$changed" ] && exit 0
code=$(printf '%s\n' "$changed" | grep -vE '(\.md$|^\.claude/)' || true)
[ -z "$code" ] && exit 0

state="$(git rev-parse --git-path claude-check)"
mkdir -p "$state"

# Fingerprint of the working tree, untracked files included, without touching the real index.
tmp_index=$(mktemp)
cp "$(git rev-parse --git-path index)" "$tmp_index" 2>/dev/null || true
tree=$(GIT_INDEX_FILE="$tmp_index" git add -A >/dev/null 2>&1 && GIT_INDEX_FILE="$tmp_index" git write-tree)
rm -f "$tmp_index"
grep -qx "$tree" "$state/passed" 2>/dev/null && exit 0

fails_file="$state/fails-${session:-unknown}"
fails=$(cat "$fails_file" 2>/dev/null || echo 0)
if [ "$fails" -ge "$MAX_FAILS" ]; then
  echo "{\"systemMessage\": \"make check is still red after $MAX_FAILS attempts; the Stop hook let this turn end. Run make check to see the failure.\"}"
  exit 0
fi

if command -v mise >/dev/null 2>&1; then run=(mise exec -- make check)
elif [ -x "$HOME/.local/bin/mise" ]; then run=("$HOME/.local/bin/mise" exec -- make check)
else run=(make check); fi

# Parallel worktrees share host port 5433: if a Postgres already listens there, reuse it
# (tests create throwaway databases) instead of failing to start a second container.
# CI=1 only makes the Makefile skip `make db`.
db_port=$(sed -n 's#^DATABASE_URL=.*@[^:/]*:\([0-9]*\)/.*#\1#p' .env 2>/dev/null | head -n1)
if nc -z localhost "${db_port:-5433}" 2>/dev/null; then export CI=1; fi

log="$state/last.log"
if "${run[@]}" >"$log" 2>&1; then
  echo "$tree" >>"$state/passed"
  tail -n 50 "$state/passed" >"$state/passed.tmp" && mv "$state/passed.tmp" "$state/passed"
  rm -f "$fails_file"
  exit 0
fi

echo $((fails + 1)) >"$fails_file"
{
  echo "make check failed (attempt $((fails + 1)) of $MAX_FAILS). Fix it before finishing. Last lines:"
  tail -n 60 "$log"
  echo "Full log: $log"
} >&2
exit 2
