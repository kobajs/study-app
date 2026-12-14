---
name: ship-ticket
description: Take one GitHub issue (a ticket made by /to-tickets) from ready-for-agent to an open, reviewed pull request - branch, implement test-first, pass make check, run the reviewer agent, open the PR with its risk tier. Use when the user types /ship-ticket <issue number>.
disable-model-invocation: true
argument-hint: <issue number>
---

# Ship a ticket

Turn issue `#$ARGUMENTS` into an open pull request that is green and reviewed. Typing `/ship-ticket` is the user's go-ahead to push the branch and open the PR for this one ticket. It is never a go-ahead to merge (beyond enabling auto-merge for a `risk:auto` PR, as step 6 says), to touch other tickets, or to change the issue.

## 1. Read the ticket and check it is on the frontier
- `gh issue view $ARGUMENTS --comments`. State its title. If it links a parent spec issue, read that too (body and comments).
- Its blockers must all be closed: `gh api repos/{owner}/{repo}/issues/$ARGUMENTS --jq .issue_dependencies_summary.blocked_by` counts the open ones (0 means it can start). Also check any "Blocked by" list in the body (see `docs/agents/issue-tracker.md`).
- It must carry the `ready-for-agent` label.
- If a blocker is open, the label is missing, or the ticket is too vague to test, stop and say what is missing. Don't guess the intent of a ticket.

## 2. Branch
- Never work on `main`. Run `git fetch origin main` first and branch from `origin/main` (a fetch doesn't move local `main`).
- If this session is already in its own worktree, branch there. Otherwise create `ticket/$ARGUMENTS-<short-slug>` from `origin/main`.
- A fresh worktree gets the `.env` files through `.worktreeinclude`, but no `frontend/node_modules`: run `npm ci` in `frontend/` before the first `make check`. If `.env` is missing anyway (a worktree made outside Claude Code), copy it from the main checkout.
- If the working tree has uncommitted changes that aren't yours, stop and ask.

## 3. Implement
- Follow Matt Pocock's `implement` skill as installed. It is user-invoked only, so the Skill tool refuses it; read its instructions instead: the newest `~/.claude/plugins/cache/mattpocock/mattpocock-skills/*/skills/engineering/implement/SKILL.md`. Follow them with issue #$ARGUMENTS as the ticket. The skills it calls (`mattpocock-skills:tdd`, `mattpocock-skills:code-review`) can be called with the Skill tool. If the file isn't there, the plugin isn't installed: stop and say so.
- Where its steps overlap with the ones below (running tests, committing, reviewing), do both: its step, then the stricter step here.
- Follow the repo's rules while doing it: root, `backend/` and `frontend/` `CLAUDE.md`, and `docs/design.md` for the area. A ticket is a vertical slice: spec → `make gen` → backend → frontend → tests, all in this one branch.
- If the ticket turns out to need a design decision that it and its spec don't settle, stop and ask. Don't settle it yourself.

## 4. Gate
- `make check` must pass. The Stop hook also runs it when a turn ends with code on the branch that hasn't passed, committed or not, but run it yourself before step 5.
- Commit on the branch, following the root `CLAUDE.md` (English, with the attribution lines).

## 5. Review
- Run the `reviewer` subagent on `origin/main...HEAD`, giving it ticket #$ARGUMENTS so it also checks the acceptance criteria. Every criterion must be met; one that isn't is a finding to fix.
- Fix every high and medium finding that holds up when you check it in the code. For a finding you decide not to fix, note why for the PR description.
- Re-run `make check` and commit the fixes.

## 6. Open the PR
- `git push -u origin HEAD`, then `gh pr create --base main` with:
  - Title: the ticket's title.
  - Body: what the slice does from the user's point of view, `Closes #$ARGUMENTS`, the reviewer's risk tier with its one-line reason, findings you decided not to fix and why, and how it was verified.
- Label the PR with the tier: `gh pr edit --add-label risk:<auto|claude|human>`.
- Auto-merge only when both say `auto`: the reviewer's tier, and the tier from the changed paths, computed with `main`'s copy of the script so the branch can't change it: `git diff --no-renames --name-only origin/main...HEAD | bash <(git show origin/main:scripts/risk-tier.sh)`. Then run `gh pr merge --auto --squash`. The `risk-gate` check passes only `auto` PRs, so anything riskier waits for a person whatever its label.
- Never run `gh pr merge` without `--auto`, and never with `--admin`.
- Otherwise leave the PR for the user: don't merge, approve or enable auto-merge.

## 7. Report
In a few lines: the PR link, the risk tier and whether it will auto-merge or waits for the user, anything you stopped on or left undone, and which tickets this one unblocks (open issues whose blockers are now all in PRs).
