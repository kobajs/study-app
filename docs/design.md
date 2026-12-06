# Study App — design and decisions

## 1. Problem and vision
The user has material and links to study from, but in the moment doesn't know what to study. The app solves that: in their free time, they pick a mode and the app hands them the next item from the pool, respecting dependencies and mixing subjects (interleaving).

Initial areas ("Senior SWE" track): frontend review, backend deep dive, distributed systems, system design, Leetcode/data structures, infra (networking, containers/Kubernetes), cloud services, AI in production apps, AI workflows and agents. References: *Cracking the Coding Interview*, *System Design Interview*, *Designing Data-Intensive Applications*.

The app is generic (any text-based track), not interview-specific. The concept list is built incrementally.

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

Key points:
- `concept_resources.segment` lets one resource (e.g. DDIA) cover several concepts.
- Everything the AI generates has `origin = 'ai'` and `status = 'suggested'` until approved.
- `attempts.context`: `post_lesson | review`; `fsrs_rating` is derived from `score`.

## 9. Scope
- **v0:** catalog CRUD + bulk import (JSON, or free text via AI), lesson + selection, AI-generated select questions (pending approval), per-concept FSRS + stages + frontier, review with select only, PWA.
- **v1:** flashcards, free text with a rubric + dispute, alternative-resource recommendations, marathon, review limit configurable in the UI, time calibration.
- **v2:** AI concept discovery (book tables of contents, roadmap.sh), graph visualization, URL ingestion.
- After v0, the app can become an infra/distributed-systems lab (async grading with a queue, observability, GitOps).

## 10. Infra and deploy
- Frontend on **Cloudflare Pages** (build `frontend/`, output `dist`, watch `frontend/**`, `api/**`).
- Backend + Postgres on **Railway** (Dockerfile in `backend/`, watch `backend/**`, `api/**`; goose on start).
- Frontend and backend deploys are isolated. Custom domain: `app.` → Pages, `api.` → Railway, CORS only for `app.` (alternative: a Pages Function proxying `/api`).
- App and database in a region close to Tokyo.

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

## 12. Next steps
1. Generate the repository skeleton (openapi, migration 0001, sqlc, Makefile, compose, workflows, main.go)
2. AI prompts to generate and grade questions
3. Initial list of concepts for one area (incremental)
