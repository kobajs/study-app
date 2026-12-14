# Domain Docs

How the engineering skills should consume this repo's domain documentation when exploring the codebase. Single-context repo: one domain, one glossary.

## Before exploring, read these

- **`docs/design.md`**: the design and every decision so far, by numbered section (modes, stages, dependencies, selection algorithm, data model, users and isolation in §12, …). It plays the role of ADRs here: read the sections that touch the area you're about to work in.
- **`GLOSSARY.md`** at the repo root, if it exists.
- The area rules in `backend/CLAUDE.md` and `frontend/CLAUDE.md`.

If `GLOSSARY.md` doesn't exist, **proceed silently**. The `/domain-modeling` skill (reached via `/grill-with-docs` and `/improve-codebase-architecture`) creates it lazily when terms actually get resolved.

## Where new decisions go

There is no `docs/adr/` folder. When a skill would write an ADR, record the decision in `docs/design.md` instead: in the section it belongs to (or a new numbered section), with the decision, the reason, and the alternative that was rejected. Keep it as prose that fits the surrounding section, the way the existing decisions are written.

## Use the glossary's vocabulary

When your output names a domain concept (in an issue title, a refactor proposal, a hypothesis, a test name), use the term as `GLOSSARY.md` and `docs/design.md` define it: area, track, concept, resource, stage, frontier, lesson, review, and so on. Don't drift to synonyms.

If the concept you need isn't in the glossary yet, that's a signal: either you're inventing language the project doesn't use (reconsider) or there's a real gap (note it for `/domain-modeling`).

## Flag decision conflicts

If your output contradicts a decision in `docs/design.md`, surface it explicitly rather than silently overriding:

> _Contradicts design §7 (selection weights live in `settings`), but worth reopening because…_
