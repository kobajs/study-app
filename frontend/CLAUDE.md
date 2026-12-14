# Frontend (React PWA): working rules

Loaded when Claude works under `frontend/`. Project-wide rules are in the root `CLAUDE.md`.

## Layout
`src/api` (`client.ts` and the generated `schema.d.ts`), `src/auth` (Neon Auth gate), `src/features/{study, review, quiz, catalog, users}`, shared pieces in `src/ui.tsx`, `src/labels.ts`, `src/due.ts`.

## Rules
- Talk to the API only through the typed `$api` hooks (`openapi-react-query`) and `openapi-fetch`. Never hand-write request or response types: they come from `api/openapi.yaml` via `npm run gen` (part of `make gen`). Never edit `src/api/schema.d.ts`.
- The PWA may run an older cached build against a newer API, so code must tolerate fields it doesn't know and never rely on a field that isn't in the spec yet.
- UI text is English.
- Non-trivial component logic goes into a pure function in a `*.ts` file next to the component, with a Vitest test (`*.test.ts`). Components stay thin. See `features/catalog/importDraft.ts` or `features/study/cards.ts`.
- The app runs on one origin (design §10): the Worker forwards `/api/*` in production and Vite proxies it in dev, so `VITE_API_BASE_URL` is empty everywhere unless the API moves to another origin. Only `src/api/client.ts` and `src/auth/client.ts` read it. Never hardcode an API URL.

## Commands
- `npm run lint` (oxlint), `npm run typecheck` (`tsc -b`), `npm run test` (Vitest), `npm run build`. `make check-frontend` runs all four.
- `npm run icons` regenerates the PWA PNG icons and `favicon.ico` from `public/icon.svg` (config in `pwa-assets.config.ts`). Commit the PNGs.
