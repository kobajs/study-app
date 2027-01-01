# Study App — design and decisions

## 1. Problem and vision
The user has material and links to study from, but in the moment doesn't know what to study. The app solves that: in their free time, they pick a mode and the app hands them the next item from the pool, respecting dependencies and mixing subjects (interleaving).

Initial areas ("Senior SWE" track): frontend review, backend deep dive, distributed systems, system design, Leetcode/data structures, infra (networking, containers/Kubernetes), cloud services, AI in production apps, AI workflows and agents. References: *Cracking the Coding Interview*, *System Design Interview*, *Designing Data-Intensive Applications*.

The app is generic (any text-based track), not interview-specific. The concept list is built incrementally.

**Several users, each with their own catalog** (§12). Resources may need private access (paid courses), and people weight and pick different material, so nothing is shared between users. The admin activates new users. Sharing a catalog (export/import) can come later.

## 2. Modes (WaniKani-style)
### Study screen (replaces the Lesson and Review tabs)
One **Study** tab replaces the separate Lesson and Review tabs. Opening the app shows how much there is to do in each mode before anything is chosen, and the category and time filters move from before the pick to after it.

Three big cards. Every count is a number of **concepts**, because the concept is the unit of picking, FSRS, stages and the frontier. Counting resources would inflate the number (one concept with three links counts three) and change it whenever a link is added, without adding anything to learn.

| Card | Count | Tap |
|---|---|---|
| **Learn** | Concepts at `available` with at least one unfinished primary resource (any category) | Picks one concept (§7.1), then the user picks which of its resources to start |
| **Practice** | Concepts with an unfinished primary `practice` resource, at `available` **or already learned** (`learning` and above, not `done`) | Picks one concept among those and goes straight to its practice resource |
| **Review** | Due concepts with an active select question (the same set `review_queue_limit` is compared against) | Starts the review queue as today |

- The Learn and Practice counts overlap (an `available` concept with a practice resource counts in both). The labels say what each one counts: "8 concepts ready", "3 to practice", "12 due".
- **Review gate on the cards:** when the review count is over `review_queue_limit`, the Learn and Practice cards show "Clear reviews first" (e.g. "52 due · lessons paused") and are disabled, instead of the user tapping and getting `review_first`. The server still enforces the gate on pick.
- **Why a separate Practice card:** practice (Leetcode, system design, a project) is a different situation from video and reading. It is long, hands-on, and done at a desk, while video and reading fill free time. In most concepts the practice comes after a video or reading.
- **Why learned concepts count for Practice:** finishing a concept's first resource moves it to `learning`, which takes it out of the frontier. If only `available` concepts were candidates, a concept's practice resource could never be picked once its video was done.
- **Empty states:** an empty card is disabled; when nothing is due, the Review card shows when the next review is ("Next review in 3h").
- The Review card starts the review quiz right away.
- The category + time pick (`POST /lessons/pick`, the rest of this section and §7) stays in the API for older cached clients, but the UI no longer uses it.

### Lesson — new material
- The user picks the category: `video` (on the train, at the gym), `reading` or `practice` (Leetcode, system design, a project). Available time is optional.
- The unit that gets picked is the **concept**; the app hands over **one primary resource** for that concept in the requested category.
- When finished: a "done" button + 1–2 quick questions about the **concept** (not about that specific resource; e.g. "why replicate data?", not "what did the author say at minute 12"). The first answer moves the concept to `learning` and into FSRS: rated `Good` if right, `Again` if wrong (so it comes back sooner). A wrong answer must not strand the concept, since its resource is already done.
- The concept's other resources are kept in reserve for when the user does badly in review (the app suggests a different format).

### Review — what is due
- Shuffled queue: due concepts (one question per concept) + due flashcards. The user stops whenever they want.
- Queue cleared → nothing until the next due date (1 day, 3 days, 1 week…).
- v0 rules: the question's level follows the stage when one matches (any level otherwise). A due concept with no active select question is left out of the queue and does not count towards `review_queue_limit`. Reloading the queue within an hour of the last answer resumes the same review session: answered concepts stay out and the order is unchanged.
- Flashcard: flip the card and self-grade (`again | hard | good | easy`).
- Concept question: a quiz in `single | multi | text` format.

### Catalog import — many concepts at once
- One JSON format for the whole catalog: areas, concepts (by area and name), their resources, their prerequisites and their review questions. Everything refers to each other **by name**, not by ID, so the file is easy to write by hand or with an LLM.
- `POST /catalog/import?dry_run=true` returns a report (what would be created, updated or left unchanged, plus errors) without writing anything; the same call without `dry_run` applies it in one transaction. The preview is the user's confirmation.
- Additive and idempotent: nothing is ever deleted, and importing the same file twice changes nothing. Matching: areas by name, concepts by area + name, resources by URL (or title + kind when there is no URL); names match case-insensitively. A concept's areas are created when missing.
- Questions (select only in v0) are matched by concept + prompt, case-insensitively. New ones are `origin = user` and `status = active` by default: for hand-written JSON the preview is the approval, so they go straight to review. A re-import updates level, format, options, answer key and explanation (an empty explanation clears it), but never the status (a rejected question stays rejected). The options of a question that already has attempts cannot change (attempts record option indexes): that is an import error, and the new version needs a different prompt. Level defaults to `recall` and format is inferred from the answer key (one correct option → `single`). The AI parse only extracts questions that are in the text, with their answers, and marks them `status: suggested`, so they are approved one by one in the catalog like generated ones.
- A prerequisite is looked up in the concept's own area first, then in any area (ambiguous names need `area`). The default kind is `hard`. Unknown prerequisites, duplicates and cycles are reported as errors; with any error nothing is written.
- Free text (a reading list, a table of contents, a Notion or CSV export) goes through `POST /catalog/import:parse`: the AI turns it into the import JSON, which the user reviews and edits before the preview. It knows the existing areas and concepts so it can reuse their names.
- Imported progress (lessons, FSRS) is never touched: re-importing a resource link keeps its progress.
- An import always goes into the caller's own catalog, and matching only looks at the caller's rows (§12).
- **Starter catalog:** a user with an empty catalog is offered "Start from the interview-prep catalog", which imports a bundled starter catalog into their account through the same import. The starter is a second file written by `catalog/build.py` (`backend/internal/starter/starter.json`, embedded in the API binary) without links that need a paid account (hub.la; the next resource of the same kind becomes primary), so other users never get primary resources they can't open; the owner's `interview-prep.json` keeps them. After that it is their copy to edit and re-weight; later changes to the bundled file don't reach it unless they import again.
- **Export (later):** `GET /catalog/export` returns the caller's catalog in the import format, so a catalog can be moved or shared as a file. Progress is not exported.

## 3. Concept stages
`locked → available → learning → firm → mastered → done`

| Stage | Meaning |
|---|---|
| locked | Some prerequisite is not met |
| available | Unlocked for a lesson |
| learning | Lesson done; short intervals |
| firm | Survived a few intervals (e.g. stability ≥ 7 days); **unlocks hard dependents** |
| mastered | Intervals of months |
| done | Leaves review |

- A correct answer moves the stage up and lengthens the interval; a wrong answer drops the concept. Below `firm` → recommend an alternative resource (v1).
- **Question level follows the stage:** `learning` → recall/definition; `firm` → trade-off; `mastered` → scenario.
- **Format follows the stage:** select in the early stages (deterministic grading), free text in the later ones (v1).

## 4. Dependencies and unlocking
- `hard`: requires the prerequisite at `firm` or above.
- `soft`: only requires the lesson done (`learning` or above).
- The graph tends to be wide (several areas in parallel), so there is almost always some unlocked branch.
- **Marathon mode** (weekends, v1): unlocks up to `marathon_depth` levels beyond the frontier; concepts unlocked this way stay `provisional = true` until they reach `firm`.
- **Load control:** instead of a fixed number of lessons per day, new lessons are blocked when the review queue exceeds `review_queue_limit` (except in marathon mode).

## 5. Questions and grading
- Questions are about the concept and apply to any of its material.
- `single`/`multi`: `correct_options`, deterministic grading.
- `text` (v1): `reference_answer` + a `rubric` with key points (e.g. "mentions replication lag", "explains the consistency trade-off"). The AI compares the answer against the rubric and returns a score + short feedback, and the score becomes the FSRS rating. A "dispute" button (`disputed`, `override_score`).
- AI generation (v0): `POST /concepts/{id}/questions:generate` asks the configured provider (`AI_PROVIDER`: `claude` by default, `AI_MODEL` defaulting to `claude-opus-5-5`; or `ollama` with `OLLAMA_MODEL`, for free local testing) with a JSON schema for the output, for `count` select questions (default 3). Without a requested level, the level follows the concept's stage. The concept's existing prompts, rejected ones included, are sent so they are not repeated. Generated questions go through the same validation as hand-written ones; invalid ones are dropped, and the rest are stored as `origin = ai`, `status = suggested`, to be approved in the catalog.
- **AI quota per user:** every user can generate questions and parse imports, and the free AI tiers (§10) are limited per provider account, not per user. Each user gets `ai_daily_calls_per_user` AI requests per day (a setting, 30 to start, counted in `ai_usage`). The quota counts user requests, not provider calls (retries and the fallback are free), and is taken before calling the provider with one atomic `INSERT … ON CONFLICT (user_id, day) DO UPDATE SET calls = ai_usage.calls + 1 RETURNING calls`, so parallel requests can't all pass; past it the API answers `429` with `Retry-After` until the next UTC day. Bringing your own API key can come later.
- **Production provider:** an OpenAI-compatible provider (`AI_PROVIDER=openai`, with a base URL, key and model) covers Groq and Gemini, which both accept the OpenAI API with a JSON schema for the output. Groq is primary and Gemini the fallback when Groq errors or rate-limits. Groq's strict schema mode only works on some models, so a reply that fails validation is retried once. Claude and Ollama stay available.
- Flashcards (v1) come from three sources: the user, the AI, or quiz mistakes (suggested at the end of a review; the user accepts them or not).

## 6. Two separate FSRS instances
- **Per concept:** fed by quiz scores; decides when the concept comes back and which stage it is in.
- **Per flashcard:** memorization of standalone facts.
- They don't mix. In the MVP, flashcards don't affect the concept's stage.

## 7. Lesson selection algorithm
```go
func PickLesson(category Kind, minutes *int, marathon bool) (*LessonPick, error) {
    if !marathon && ReviewQueueSize() > settings.ReviewQueueLimit {
        return nil, ErrReviewFirst
    }
    available := Frontier()
    if marathon {
        available = append(available, ExpandFrontier(available, settings.MarathonDepth)...)
    }
    cands := Candidates(available, category, minutes) // primary resources in the category, not done, fitting in the time (+20% slack)
    if len(cands) == 0 {
        // try the other categories with the same time
        if alts := OtherCategoriesWithCandidates(available, category, minutes); len(alts) > 0 {
            return nil, SuggestCategories(alts) // "No video fits in 10 min. There are 3 readings and 1 practice."
        }
        if ReviewQueueSize() > 0 {
            return nil, SuggestReview()
        }
        return nil, ErrNothingToStudy
    }
    for i := range cands {
        cands[i].Score = Score(cands[i])
    }
    return WeightedPick(TopK(cands, 5)), nil // softmax with temperature
}

func Score(c Cand) float64 {
    s := 0.0
    s += w.Area       * AreaWeight(c.Concept.AreaID)
    s += w.Unlock     * UnlockValue(c.Concept)           // transitive descendants / graph maximum
    s += w.InProgress * boolF(c.CR.Progress == InProgress)
    s -= w.RecentArea * RecentAreaPenalty(c.Concept.AreaID) // 1.0 last session, 0.5 the one before
    s -= w.Provisional * boolF(c.Concept.Provisional)
    return s
}
```
- Initial weights: area 1.0, unlock 0.8, in_progress 0.5, recent_area 0.7, provisional 0.3; temperature 0.5. All in `settings`.
- When nothing fits in the time: **suggest another category** (decided), rather than offering a larger resource in parts.
- Future: a "skip" button with a temporary penalty on the rejected candidate.

### 7.1 Concept-first pick (the Study screen in §2)
Same weights, top-K and softmax, but scored **per concept** with no category or time filter. The user chooses the resource after the pick.

```go
func PickConcept(mode Mode /* learn | practice */, exclude []ConceptID) (*ConceptPick, error) {
    if ReviewQueueSize() > settings.ReviewQueueLimit {
        return nil, ErrReviewFirst
    }
    var cands []Concept
    switch mode {
    case Learn:    // frontier concepts with any unfinished primary resource
        cands = Frontier().WithUnfinishedPrimary(AnyCategory)
    case Practice: // available or learned (not done) concepts with an unfinished primary practice resource
        cands = ConceptsWithUnfinishedPrimary(Practice, StagesAvailableThroughMastered)
    }
    cands = cands.Without(exclude) // "Something else" in this sitting
    if len(cands) == 0 {
        return nil, SuggestOtherModes() // Practice / Review counts, or nothing
    }
    for i := range cands {
        cands[i].Score = ScoreConcept(cands[i])
    }
    c := WeightedPick(TopK(cands, settings.PickTopK)) // softmax with temperature
    return &ConceptPick{Concept: c, Resources: c.UnfinishedPrimaryResources()}, nil
}
```
- `ScoreConcept` is `Score` with the per-resource term lifted to the concept: `in_progress` is true when **any** of the concept's primary resources is in progress. Area weight, unlock value, recent-area penalty and provisional are already per concept.
- **Keep the softmax, don't take the top score every time.** Always taking the highest score would show the same concept on every tap until it is finished. Top-K + temperature gives variety. "Something else" adds the concept to `exclude` for the current sitting and draws again, and it is the first version of the skip button above (no penalty stored yet).
- **Resource choice (Learn):** the pick returns every unfinished primary resource of the concept, each with category and duration (segment minutes, else resource minutes, else unknown). Order: in progress first, then video, reading, practice. Practice is offered too, because a concept can be practice-only. When the concept also has an unfinished video or reading, the practice option is marked "usually after a video or reading". Showing durations replaces the time filter.
- **Starting:** choosing a resource creates the lesson session and marks the resource `in_progress`, as the current pick does. Nothing is written until the user chooses, so browsing the pick and pressing "Something else" leaves no state behind.
- **Follow-up lessons** (a concept already in FSRS, e.g. practice after the video): completing one marks the resource done but neither reschedules the concept nor asks post-lesson questions (`follow_up: true` in the response). The review queue already tests it.
- **Starting a lesson** checks the review gate again, and that the resource is a primary, unfinished link of the concept. The concept must be `available`, or already learned (not `done`) when the resource is a practice.
- The Practice pick uses the same score. The recent-area penalty still applies, so practice keeps interleaving areas.

## 8. Data model
v0: `settings`, `tracks`, `areas`, `concepts`, `concept_edges`, `resources`, `concept_resources` (with `segment`, e.g. "ch. 5", "12:30–25:00", "problem #146"), `concept_mastery`, `questions`, `study_sessions`, `attempts`.
v1 (`0002`): `flashcards`, `card_reviews`, `session_items`, `recommendations`.

Multi-user (§12): `users`, `ai_usage`, and a `user_id` on every catalog and progress table.

Key points:
- `concept_resources.segment` lets one resource (e.g. DDIA) cover several concepts.
- Everything the AI generates has `origin = 'ai'` and `status = 'suggested'` until approved.
- `attempts.context`: `post_lesson | review`; `fsrs_rating` is derived from `score`.

## 9. Scope
- **v0:** catalog CRUD + bulk import (JSON, or free text via AI), lesson + selection, AI-generated select questions (pending approval), per-concept FSRS + stages + frontier, review with select only, PWA.
- **Before the first deploy:** multi-user (§12), the per-user AI quota and the OpenAI-compatible provider (§5), and the deploy in §10.
- **v1:** flashcards, free text with a rubric + dispute, alternative-resource recommendations, marathon, review limit configurable in the UI, time calibration.
- **v2:** AI concept discovery (book tables of contents, roadmap.sh), graph visualization, URL ingestion.
- After v0, the app can become an infra/distributed-systems lab (async grading with a queue, observability, GitOps).

## 10. Infra and deploy
| Part | Service | Notes |
|---|---|---|
| Frontend | **Cloudflare Workers** (static assets, `frontend/wrangler.jsonc`) | Free. Builds `frontend/`; preview builds on other branches |
| API | **Fly.io**, region `sin` (Singapore) | One shared-cpu-1x machine, always running. Free plan: $5 of usage a month, which covers it |
| Postgres + Auth | **Neon** project `study-app`, `aws-ap-southeast-1` (Singapore), branch `production` | Free plan. Managed Better Auth, Google sign-in |
| AI | **Groq**, with **Gemini** as fallback (§5) | Free tiers, limited per account |
| Domain | none for now | Later: point `app.` at the Worker, add it to Neon Auth's trusted domains, and add its redirect URI to our Google OAuth client |

- **One origin, no domain:** the app runs on the Worker's `*.workers.dev` URL, and the Worker forwards `/api/*` (including the Neon Auth proxy at `/api/auth/*`) to the Fly API. Static files are served without running the Worker script (`run_worker_first` only for `/api/*`). The browser only ever talks to one site, so the Neon Auth session cookie is first-party (Safari keeps it), CORS is not needed, and `VITE_API_BASE_URL` stays empty. Without this, `*.workers.dev` and `*.fly.dev` are different sites and Safari would drop the session.
- The Worker passes the browser's `Origin` and `Set-Cookie` through unchanged: Neon Auth checks the `Origin` against the branch's trusted domains, so the `workers.dev` origin is added there.
- The Fly URL stays reachable directly; it is protected by auth like any other client. `CORS_ORIGINS` stays empty.
- **Region:** Neon has no Tokyo region and a project's region can't change, so the API runs next to the database in Singapore. Each request makes several queries, so the API–database hop matters more than the phone–API hop (one per request).
- **API deploy:** the existing `backend/Dockerfile`, a `fly.toml` with the health check on `/api/v1/health`, migrations on start over `DATABASE_URL_UNPOOLED` (one machine, so no concurrent migrations), and secrets set with `fly secrets`. Fly has no spending cap: usage past $5 moves the account to pay-as-you-go, so set a billing alert.
- **Before inviting anyone:** replace Neon's shared Google credentials (for development; the consent screen shows Neon's branding) with our own Google OAuth client.
- **Preview builds** run on other origins, which aren't trusted domains, so sign-in only works on the production Worker.
- Frontend and backend deploys stay independent (frontend on `frontend/**`, `api/**`; API on `backend/**`, `api/**`).

## 11. v0 routes
| Route | Purpose |
|---|---|
| `GET/POST/PATCH/DELETE /api/v1/{areas,concepts,resources}` | Catalog |
| `POST /api/v1/concepts/{id}/edges` | Dependencies |
| `POST /api/v1/lessons/pick` | `{category, minutes?, marathon?}` → a resource or a category suggestion |
| `POST /api/v1/lessons/{id}/complete` | Marks as done, returns quick questions |
| `GET /api/v1/reviews/queue` | Due review queue |
| `POST /api/v1/attempts` | Answers; updates FSRS and stage |
| `POST /api/v1/concepts/{id}/questions:generate` | AI suggests questions |
| `POST /api/v1/catalog/import?dry_run=` | Bulk import (preview or apply) |
| `POST /api/v1/catalog/import:parse` | AI turns free text into the import JSON |

Study screen (§2, §7.1). These were added alongside the existing routes, so `/api/v1` stays valid for an older cached PWA:

| Route | Purpose |
|---|---|
| `GET /api/v1/study/summary` | Card counts: `{learn, practice, review, review_queue_limit, next_review_at?}` |
| `POST /api/v1/concepts:pick` | `{mode: learn \| practice, exclude?: [conceptId]}` → a concept and its unfinished primary resources, or a suggestion |
| `POST /api/v1/lessons` | `{concept_id, resource_id}` → starts the lesson the user chose (session + `in_progress`) |

`POST /lessons/pick` stays until no client uses it.

Multi-user (§12). Added routes, so `/api/v1` stays valid:

| Route | Purpose |
|---|---|
| `GET /api/v1/me` | The caller: `{id, email, role, status}`. Lets the app show the waiting screen and the admin screen |
| `GET /api/v1/admin/users` | Admin: every user with status and sign-up date |
| `PATCH /api/v1/admin/users/{id}` | Admin: `{status: active \| disabled}` |
| `POST /api/v1/catalog/starter` | Imports the bundled starter catalog into the caller's catalog (same report as the import) |
| `GET /api/v1/catalog/export` | Later: the caller's catalog in the import format |

## 12. Users, auth and ownership
Sign-in is Google only, through Neon Auth and the API's same-site proxy at `/api/auth/*` (see the README). A `users` table decides who may use the app, and every row has an owner.

### Users and activation
- `users`: `id` (text, the token's `sub`), `email`, `role` (`admin | member`), `status` (`pending | active | disabled`), `created_at`. It does not reference Neon's `neon_auth` schema, which doesn't exist in local and test databases.
- A user's row is created on their first API request, as a `pending` member; nobody is special at sign-in. Only Google-verified emails are accepted, as today.
- **The first admin is promoted by hand:** after their first sign-in, one `UPDATE users SET role = 'admin', status = 'active'` in the database (the README has it). There is no route or setting that makes an admin. Why: it is the usual flow for a managed sign-in (Neon Auth itself has no setting that names the first admin), it needs no extra variable the API must have to start, and it happens once per database.
- `pending` and `disabled` users get `403` on every secured spec route except `GET /me`; `/health` and the auth proxy at `/api/auth/*` (needed to sign out) are outside the gate, so the app shows "Waiting for access" instead of an error. The admin activates them from an admin screen. Sign-up itself stays open on Neon's side (it has no allowlist yet); this gate is what keeps strangers out.
- Creating a user also creates their first track, so areas always have one. Both happen in one transaction: the user is inserted with `ON CONFLICT (id) DO NOTHING`, and the track only when that insert added a row, because the app sends several requests at once on load and the first two can both miss the user.
- The migration drops `areas.track_id DEFAULT 1` (track 1 becomes `local`'s); area inserts, in CRUD and import, set `track_id` to the caller's first track.
- Why a waiting state rather than an invite list: with Google-only sign-in the admin would have to collect addresses in advance, and a typo locks the person out. Activating someone who already signed in needs nothing from them.

### How the API knows the caller
- The verifier (`internal/auth`) returns the caller (`sub`, `email`) instead of only an error. The auth middleware loads or creates the `users` row, applies the status gate, and puts the user in the request context. Handlers pass `user_id` to every store call.
- Admin routes check `role = admin` in the handler.
- `AUTH_DISABLED=true` (local runs, httpapi tests) acts as a fixed user, `local`, active and admin, so per-user queries work without sign-in.

### Ownership in the schema
- Every catalog table gets `user_id NOT NULL`: `tracks`, `areas`, `concepts`, `resources`, `questions`. Name constraints become per user (`tracks UNIQUE (user_id, name)`; areas and concepts are already unique within their track or area).
- The tables that link two rows also get `user_id`: `concept_edges`, `concept_resources`, `attempts`. Their foreign keys go to `(user_id, id)` on both sides (each referenced table gets `UNIQUE (user_id, id)`), so Postgres refuses an edge between two users' concepts or a link to someone else's resource, even if the Go code has a bug. The same goes for the references in `study_sessions` (concept, resource, area) and `attempts.session_id`; those keep `ON DELETE SET NULL`, written with a column list (`ON DELETE SET NULL (concept_id)`, Postgres 15+) so a delete never nulls `user_id`. Every composite foreign key is `ON UPDATE CASCADE` and `DEFERRABLE`, so a catalog can move to another user with one update per root table (below), with the checks deferred until every root table has moved (a link between a concept and a resource is only valid again once both have).
- **Progress needs no new tables.** Every concept and resource belongs to one user, so `concept_mastery`, `concept_resources.progress` and the `concept_status` view are already per user. `concept_mastery` and `study_sessions` get `user_id` so the queries can filter on it directly (the review queue, the recent-area penalty).
- `settings` stays global (algorithm parameters). Area weights are on `areas`, so each user already has their own. Per-user setting overrides come with the configurable review limit (v1).
- `ai_usage (user_id, day, calls)` counts AI calls for the daily quota (§5).
- **Existing rows** go to the `local` user in the migration. Production is not empty (the migrations already ran on Neon, so at least the seeded track exists). After the admin's first sign-in, a one-off update moves `local`'s rows to the admin's id: one `UPDATE … SET user_id` per root table (`tracks`, `resources`, `study_sessions`, `concept_mastery`) after `SET CONSTRAINTS ALL DEFERRED`, and `ON UPDATE CASCADE` carries the children along (the README has the SQL; `TestMoveCatalogToAnotherUser` runs it).

### Isolation between users
A missing `WHERE user_id = …` would let one user read or change another's data by guessing an id, so three layers:
- Every query filters by the caller's `user_id`; another user's row answers `404`, the same as a missing one.
- The composite foreign keys above make cross-user links impossible.
- An integration test signs in as two users (a fake verifier maps test tokens to users), creates data as A, then calls **every route in the spec** as B: routes with an id of A's answer `404`; list and summary routes (`GET /concepts`, `GET /questions`, `/study/summary`, `/reviews/queue`) return none of A's rows; and creating rows that reference A's ids (edges, attempts, lessons) answers `404`. It walks the spec, so a new route can't skip it.

Postgres row-level security could be a second layer later; it needs a session setting on every request, so it is not in the first version.

## 13. Next steps
1. Generate the repository skeleton (openapi, migration 0001, sqlc, Makefile, compose, workflows, main.go)
2. AI prompts to generate and grade questions
3. Initial list of concepts for one area (incremental)
