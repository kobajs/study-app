#!/usr/bin/env bash
# The risk gate for one pull request (.github/workflows/risk-gate.yml). Fails when:
#   - the changed paths make the PR riskier than `auto`: only risk:auto PRs may merge
#     on their own, so a person merges the rest (with the ruleset bypass), or
#   - a risk:* label claims a lower tier than the changed paths.
# Inputs (env): CHANGED (newline-separated paths, both names of a rename),
#   REMOVED (newline-separated paths that are gone: deleted, or the old name of a
#   rename), LABELS (space-separated).
set -euo pipefail

rank() { case "$1" in auto) echo 0 ;; claude) echo 1 ;; human) echo 2 ;; *) echo -1 ;; esac; }

path_tier=$(printf '%s\n' "${CHANGED:-}" | "$(dirname "$0")/risk-tier.sh")
# Deleting a test removes a safety net for every later PR: a person decides that.
if printf '%s\n' "${REMOVED:-}" | grep -qE '(_test\.go|\.test\.tsx?)$'; then
  path_tier=human
fi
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

if [ "$path_tier" != auto ]; then
  echo "::error::Needs a person: this PR is $path_tier by its paths, and only risk:auto PRs merge on their own. Review it and merge with the ruleset bypass."
  status=1
fi

[ "$status" = 0 ] && echo "Risk gate passed: risk:auto, may merge on its own."
exit "$status"
