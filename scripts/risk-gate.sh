#!/usr/bin/env bash
# The risk gate for one pull request. Fails when:
#   - auto-merge is on, but the changed paths make the PR riskier than `auto`, or
#   - a risk:* label claims a lower tier than the changed paths allow.
# Inputs (env): CHANGED (newline-separated paths), LABELS (space-separated), AUTO_MERGE (true|false).
set -euo pipefail

rank() { case "$1" in auto) echo 0 ;; claude) echo 1 ;; human) echo 2 ;; *) echo -1 ;; esac; }

path_tier=$(printf '%s\n' "${CHANGED:-}" | "$(dirname "$0")/risk-tier.sh")
echo "Tier from changed paths: $path_tier"

status=0
for label in ${LABELS:-}; do
  case "$label" in
    risk:*)
      claimed=${label#risk:}
      if [ "$(rank "$claimed")" -lt "$(rank "$path_tier")" ]; then
        echo "::error::Label $label claims less risk than the changed paths ($path_tier). Relabel it risk:$path_tier."
        status=1
      fi
      ;;
  esac
done

if [ "${AUTO_MERGE:-false}" = true ] && [ "$path_tier" != auto ]; then
  echo "::error::Auto-merge is on, but this PR is $path_tier by its paths: only risk:auto PRs may merge on their own. Turn auto-merge off; a person merges it."
  status=1
fi

[ "$status" = 0 ] && echo "Risk gate passed."
exit "$status"
