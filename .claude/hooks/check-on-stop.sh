#!/usr/bin/env bash
# Stop hook: when Claude ends a turn with code that hasn't passed `make check`, run it.
# Covers uncommitted changes and commits on a branch ahead of main (work is often
# committed inside the turn, leaving a clean tree).
# Red: exit 2 with the tail of the output, so Claude keeps working on it.
# Green: remember the tree so the same code isn't checked again.
# Skips: main itself, Markdown/.claude-only changes, a tree that already passed.
# Gives up after MAX_FAILS red runs on the same tree (a changed tree starts over).
set -uo pipefail

MAX_FAILS=3
input=$(cat)
field() { printf '%s' "$input" | sed -n "s/.*\"$1\" *: *\"\([^\"]*\)\".*/\1/p" | head -n1; }
session=$(field session_id)
cwd=$(field cwd)

# Check the checkout the session works in (a worktree, possibly), not where it started.
dir="${cwd:-${CLAUDE_PROJECT_DIR:-$(pwd)}}"
cd "$dir" 2>/dev/null || cd "${CLAUDE_PROJECT_DIR:-.}" || exit 0
top=$(git rev-parse --show-toplevel 2>/dev/null) || exit 0
cd "$top" || exit 0

is_code() { grep -vE '(\.md$|^\.claude/)' | grep -q .; }

# Uncommitted paths; for renames keep both sides ("old -> new").
dirty=$(git status --porcelain --untracked-files=all | cut -c4- | awk '{n=split($0,a," -> "); for(i=1;i<=n;i++) print a[i]}')

base=$(git rev-parse -q --verify origin/main || git rev-parse -q --verify main)
committed=""
if [ -n "$base" ] && [ "$(git rev-parse HEAD)" != "$(git rev-parse "$base")" ]; then
  committed=$(git diff --name-only "$base"...HEAD 2>/dev/null)
fi

if ! printf '%s\n' "$dirty" | is_code && ! printf '%s\n' "$committed" | is_code; then
  exit 0
fi

state="$(git rev-parse --git-path claude-check)"
mkdir -p "$state"

# Fingerprint of the working tree (untracked files included) without touching the real index.
tmp_index="$state/index.tmp"
rm -f "$tmp_index"
cp "$(git rev-parse --git-path index)" "$tmp_index" 2>/dev/null || true
tree=$(GIT_INDEX_FILE="$tmp_index" git add -A >/dev/null 2>&1 && GIT_INDEX_FILE="$tmp_index" git write-tree 2>/dev/null)
rm -f "$tmp_index"
if [ -n "$tree" ] && grep -qx "$tree" "$state/passed" 2>/dev/null; then exit 0; fi

# Failures are counted per session and per tree: "<tree> <count>".
fails_file="$state/fails-${session:-unknown}"
last_tree="" fails=0
if [ -f "$fails_file" ]; then read -r last_tree fails <"$fails_file" || true; fi
[ "${last_tree:-}" = "${tree:-none}" ] || fails=0
fails=${fails:-0}
if [ "$fails" -ge "$MAX_FAILS" ]; then
  echo "{\"systemMessage\": \"make check is still red after $MAX_FAILS attempts on this code; the Stop hook let this turn end. Run make check to see the failure.\"}"
  exit 0
fi

# Parallel worktrees share host port 5433: if a Postgres already listens there, reuse it
# (tests create throwaway databases) instead of failing to start a second container.
# CI=1 only makes the Makefile skip `make db`.
db_port=$(sed -n 's#^DATABASE_URL=.*@[^:/]*:\([0-9]*\)/.*#\1#p' .env 2>/dev/null | head -n1)
if nc -z localhost "${db_port:-5433}" 2>/dev/null; then export CI=1; fi

if command -v mise >/dev/null 2>&1; then run=(mise exec -- make check)
elif [ -x "$HOME/.local/bin/mise" ]; then run=("$HOME/.local/bin/mise" exec -- make check)
else run=(make check); fi

log="$state/last.log"
if "${run[@]}" >"$log" 2>&1; then
  if [ -n "$tree" ]; then
    echo "$tree" >>"$state/passed"
    tail -n 50 "$state/passed" >"$state/passed.tmp" && mv "$state/passed.tmp" "$state/passed"
  fi
  rm -f "$fails_file"
  exit 0
fi

echo "${tree:-none} $((fails + 1))" >"$fails_file"
{
  echo "make check failed (attempt $((fails + 1)) of $MAX_FAILS on this code). Fix it before finishing. Last lines:"
  tail -n 60 "$log"
  echo "Full log: $log"
  if [ ! -f .env ]; then echo "Note: this checkout has no .env; copy it from the main checkout."; fi
} >&2
exit 2
