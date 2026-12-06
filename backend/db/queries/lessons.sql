-- ReviewQueueSize counts due concepts that can be reviewed: a concept with
-- no active select question cannot be, so it does not block lessons either.
-- name: ReviewQueueSize :one
SELECT count(*) FROM concept_mastery m
WHERE m.stage <> 'done' AND m.due <= sqlc.arg(now)::timestamptz
  AND EXISTS (
    SELECT 1 FROM questions q
    WHERE q.concept_id = m.concept_id AND q.status = 'active' AND q.format IN ('single', 'multi')
  );

-- StudyCandidates returns every primary, unfinished resource of every
-- concept that is available or already learned (not done), with its stage.
-- The Study screen filters them in Go: Learn takes available concepts, and
-- Practice also takes learned ones.
-- name: StudyCandidates :many
SELECT cr.concept_id, cr.resource_id, r.kind AS category,
       cr.minutes AS segment_minutes, r.minutes AS resource_minutes,
       cr.progress, c.area_id, c.provisional, a.weight AS area_weight, s.stage
FROM concept_resources cr
JOIN resources r ON r.id = cr.resource_id
JOIN concepts c ON c.id = cr.concept_id
JOIN areas a ON a.id = c.area_id
JOIN concept_status s ON s.concept_id = c.id
WHERE s.stage NOT IN ('locked', 'done') AND cr.is_primary AND cr.progress <> 'done';

-- NextReviewAt: when the next reviewable concept (see ReviewQueueSize)
-- becomes due; no rows when none is scheduled.
-- name: NextReviewAt :one
SELECT m.due FROM concept_mastery m
WHERE m.stage <> 'done' AND m.due > sqlc.arg(now)::timestamptz
  AND EXISTS (
    SELECT 1 FROM questions q
    WHERE q.concept_id = m.concept_id AND q.status = 'active' AND q.format IN ('single', 'multi')
  )
ORDER BY m.due
LIMIT 1;

-- DescendantCounts: how many concepts transitively depend on each concept.
-- name: DescendantCounts :many
WITH RECURSIVE d(root, id) AS (
    SELECT e.prereq_id, e.concept_id FROM concept_edges e
    UNION
    SELECT d.root, e.concept_id FROM d JOIN concept_edges e ON e.prereq_id = d.id
)
SELECT root AS concept_id, count(DISTINCT id)::integer AS descendants FROM d GROUP BY root;

-- RecentLessonAreas: areas of the most recently completed lessons, newest first.
-- name: RecentLessonAreas :many
SELECT area_id::bigint FROM study_sessions
WHERE mode = 'lesson' AND completed_at IS NOT NULL AND area_id IS NOT NULL
ORDER BY completed_at DESC
LIMIT $1;

-- name: CreateLessonSession :one
INSERT INTO study_sessions (mode, category, minutes, concept_id, resource_id, area_id)
VALUES ('lesson', $1, $2, $3, $4, $5)
RETURNING *;

-- name: CreateReviewSession :one
INSERT INTO study_sessions (mode) VALUES ('review') RETURNING *;

-- name: GetSession :one
SELECT * FROM study_sessions WHERE id = $1;

-- name: CompleteSession :one
UPDATE study_sessions SET completed_at = now()
WHERE id = $1 AND completed_at IS NULL
RETURNING *;

-- name: SetResourceProgress :exec
UPDATE concept_resources SET
    progress = $3,
    completed_at = CASE WHEN $3 = 'done' THEN now() ELSE completed_at END
WHERE concept_id = $1 AND resource_id = $2;

-- name: GetConceptResource :one
SELECT cr.concept_id, cr.segment, cr.minutes AS segment_minutes, cr.is_primary, cr.progress,
       sqlc.embed(r)
FROM concept_resources cr
JOIN resources r ON r.id = cr.resource_id
WHERE cr.concept_id = $1 AND cr.resource_id = $2;

-- PostLessonQuestions: up to n active questions, recall first, otherwise random.
-- name: PostLessonQuestions :many
SELECT * FROM questions
WHERE concept_id = $1 AND status = 'active'
ORDER BY (level = 'recall') DESC, random()
LIMIT $2;

-- LockSession: GetSession with a row lock, held until the transaction ends.
-- name: LockSession :one
SELECT * FROM study_sessions WHERE id = $1 FOR UPDATE;

-- name: DeleteSession :exec
DELETE FROM study_sessions WHERE id = $1;

-- OtherOpenLessons: whether another unfinished lesson session (other than
-- the given one) is on the same concept resource, i.e. it was in progress
-- before this pick.
-- name: OtherOpenLessons :one
SELECT EXISTS (
    SELECT 1 FROM study_sessions
    WHERE mode = 'lesson' AND completed_at IS NULL AND id <> sqlc.arg(id)::bigint
      AND concept_id = sqlc.arg(concept_id)::bigint AND resource_id = sqlc.arg(resource_id)::bigint
) AS open;
