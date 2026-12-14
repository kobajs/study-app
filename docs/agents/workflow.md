# Agentic workflow: from idea to merged PR

Work reaches `main` through skills, mostly from the `mattpocock-skills` plugin, plus two of this repo's own (`.claude/skills/`). Each step's skill holds its details; this page is the map.

## 0. Make the work clear
- **A feature**: `/grill-with-docs` interviews the user until it is clear; durable decisions go into `docs/design.md`, not a separate ADR folder. Then `/to-spec` (a spec issue) and `/to-tickets` (vertical-slice sub-issues with native "blocked by" links and the `ready-for-agent` label).
- **Too foggy for one spec**: `/wayfinder` charts the open decisions as tickets first and works them one per session; its destination is usually a spec.
- **A screen flow or state model to check**: `prototype`, a throwaway, deleted afterwards.
- **A bug**: `/triage` reproduces it, labels it `bug`, and posts an agent brief, then moves it to `ready-for-agent` (or `needs-info`, `ready-for-human`, `wontfix`). An unconfirmed bug never goes to an agent.

## 1. Ship one ticket
`/ship-ticket <issue>` takes one `ready-for-agent` ticket or bug through: branch → plan (a short issue comment, scaled to the ticket; architecture and UI questions stop for the user) → test-first implementation (`tdd`, or `diagnosing-bugs` with a failing regression test) → `make check` → proof in the running app, per acceptance criterion → `reviewer` subagent → PR with a risk tier and an **Evidence** section → follow-up on CI and review comments (Auto-fix in the desktop app, `/steward` elsewhere).

`/run-frontier <spec issue>` runs a spec's unblocked tickets, one session per ticket in its own worktree running `/ship-ticket`, one at a time for now (slices tend to conflict on the API spec and generated code). Re-run it to advance.

Worktrees get the `.env` files through `.worktreeinclude`; run `npm ci` in `frontend/` in a fresh one. All worktrees share one local Postgres (`make db` reuses the one already on the port): tests use throwaway databases, but `make migrate` and dev data are shared.

## 2. Pull requests
- `ci.yml`'s `ci-ok` job is the one required check (it always runs; skipped path-filtered jobs count as passed), and the `main` ruleset has no bypass. The ruleset also requests a Copilot review; address it like any other review.
- Before proposing any PR, run the `reviewer` subagent on the branch's diff and fix what it reports. Put its risk tier (`auto`, `claude`, `human`) and the reason in the PR description, and label the PR `risk:<tier>`. The tier tells the user how closely to review.
- Never merge a PR or enable auto-merge: the user merges every PR. Fix what CI or the review reports and push again.

## 3. Learn from every miss
The user's review is the last brake, and what it catches should become an earlier one.
- When the user's review of a PR finds something that `make check`, the proof step and the `reviewer` all missed, they label the PR `human-caught`.
- Each `human-caught` PR gets a `/retro` (user-invoked) on the session that built it. A mechanical miss becomes a check (a lint rule, a test, a `make check` step); a judgement miss becomes a `reviewer` rule; a missing fact becomes a pointer in the right `CLAUDE.md` or doc.

## Auto-merge: earned per tier
Auto-merge is off. It comes back one tier at a time, on data:
1. `risk:auto` first, once its last 10 merged PRs carry no `human-caught` label: `gh pr list --state merged --label risk:auto --limit 10 --json number,labels --jq '[.[] | select(any(.labels[]; .name == "human-caught"))] | length'` prints 0.
2. Then `risk:claude`, on the same test.
3. `risk:human` never.

Only the user turns it on, and only the user decides how (GitHub's native auto-merge, per PR, with `ci-ok` required, is the likely route). Agents don't propose or build it: no `gh pr merge` in any form, and no custom merge workflow (the one removed in #15 needed a bypass that let red CI through). When a tier that already auto-merges gets a `human-caught` PR, the user stops auto-merging it until the streak is back.
