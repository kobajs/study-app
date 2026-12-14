# Triage Labels

The skills speak in terms of five canonical triage roles. This file maps those roles to the actual label strings used in this repo's issue tracker.

| Label in mattpocock/skills | Label in our tracker | Meaning                                  |
| -------------------------- | -------------------- | ---------------------------------------- |
| `needs-triage`             | `needs-triage`       | Maintainer needs to evaluate this issue  |
| `needs-info`               | `needs-info`         | Waiting on reporter for more information |
| `ready-for-agent`          | `ready-for-agent`    | Fully specified, ready for an AFK agent  |
| `ready-for-human`          | `ready-for-human`    | Requires human implementation            |
| `wontfix`                  | `wontfix`            | Will not be actioned                     |

Category roles, one per triaged issue:

| Label in mattpocock/skills | Label in our tracker | Meaning                       |
| -------------------------- | -------------------- | ----------------------------- |
| `bug`                      | `bug`                | Something is broken           |
| `enhancement`              | `enhancement`        | New feature or improvement    |

`/ship-ticket` takes a `bug` + `ready-for-agent` issue down its bug path (regression test first), so a bug only gets `ready-for-agent` once `/triage` has reproduced it and posted an agent brief. Tickets from `/to-tickets` carry no category label and are treated as feature slices.

PR labels, outside triage: `risk:auto`, `risk:claude`, `risk:human` (set by `/ship-ticket` from the `reviewer`'s tier), and `human-caught` (set by the user on a PR whose review found what the agents missed; see `docs/agents/workflow.md`).

When a skill mentions a role (e.g. "apply the AFK-ready triage label"), use the corresponding label string from this table.

Edit the "Label in our tracker" column to match whatever vocabulary you actually use.
