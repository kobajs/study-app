---
name: run-frontier
description: Orchestrate a spec's tickets - find the frontier (open ready-for-agent sub-issues with no open blocker and nobody on them), start one Claude Code session per ticket in its own worktree running /ship-ticket, up to the cap (1 for now), and report what is running, merged, and waiting on the user. Re-run it to advance. Use when the user types /run-frontier <spec issue number>.
disable-model-invocation: true
argument-hint: <spec issue number>
---

# Run the frontier

Advance spec issue `#$ARGUMENTS` (the parent that `/to-tickets` hung its tickets under). Typing `/run-frontier` is the user's go-ahead to start one session per frontier ticket below the cap, each running `/ship-ticket`, which may push and open PRs as that skill says. It is not a go-ahead to merge anything, edit tickets beyond claiming them, or work on tickets outside this spec.

You orchestrate; you don't implement. Never edit code in this session.

## 1. Read the state
- The spec: `gh issue view $ARGUMENTS`.
- Its tickets: `gh api --paginate repos/{owner}/{repo}/issues/$ARGUMENTS/sub_issues --jq '.[] | {number, title, state, assignees: [.assignees[].login], labels: [.labels[].name], open_blockers: .issue_dependencies_summary.blocked_by}'`.
- The PRs that close them: `gh pr list --state all --limit 100 --json number,state,url,labels,closingIssuesReferences`, matched on `closingIssuesReferences[].number` (not on text in the body).

Sort every ticket into one bucket:
- **done**: closed (its PR merged with `Closes #n`).
- **waiting on the user**: an open PR (the user reviews and merges every one), including one whose checks failed.
- **running**: assigned, with no PR yet.
- **stale**: assigned with no PR, and no session of yours is working on it (it was stopped, failed, or started elsewhere). Don't count it against the cap; list it for the user, who can unclaim it (`gh issue edit <n> --remove-assignee @me`) so the next run starts it again.
- **frontier**: open, `ready-for-agent`, no assignee, 0 open blockers, no open PR.
- **blocked**: open blockers. Name which ticket(s) gate it, and whether those are waiting on the user.
- **needs a person**: open but not `ready-for-agent` (`needs-info`, `ready-for-human`, …).

## 2. Start the frontier, up to the cap
- At most **1** ticket running at once: start `1 − running` frontier tickets, in issue-number order. Parallel slices mostly touch `api/openapi.yaml` and the generated code, so they conflict; raise the cap once real runs show how often.
- For each: claim it first (`gh issue edit <n> --add-assignee @me`), then start a new session:
  - In the Claude desktop app: its start-session tool, as a session the user asked for, with fresh context, in its own worktree, titled `#<n> <ticket title>`, and with exactly `/ship-ticket <n>` as its prompt. The command must be the whole first message: `/ship-ticket` is user-invoked only, so it runs only as a session's opening message.
  - Without such a tool, don't start anything: list the commands for the user to run instead, one per ticket, e.g. in separate terminals.
- If the app refuses a start (it does on turns that an event, not the user, started), offer each ticket as a session for the user to start, and unclaim the ones that didn't start (`--remove-assignee @me`).

## 3. Report
A short table: ticket, bucket, PR link and risk tier where there is one. Then:
- What needs the user, most blocking first: PRs to review and merge, with their risk tier (an open PR holds every ticket it blocks), tickets that need info, and sessions that stopped with a question.
- If nothing is running, nothing is on the frontier, and tickets remain: say what holds them.
- If every ticket is done: say the spec is complete, and suggest closing the spec issue. Don't close it yourself.

## Re-running
`/run-frontier` is safe to re-run at any time: claimed tickets aren't started twice, and finished ones become done. Re-run it after merging a PR or answering a ticket's question, or when the started sessions report back. When a session you started ends its turn, re-read the state (step 1) and start what is newly unblocked if this turn allows it; otherwise just report.
