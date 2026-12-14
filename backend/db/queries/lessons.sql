-- ReviewQueueSize counts due concepts that can be reviewed: a concept with
-- no active select question cannot be, so it does not block lessons either.
-- name: ReviewQueueSize :one
SELECT count(*) FROM concept_mastery m
WHERE m.user_id = @user_id AND m.stage <> 'done' AND m.due <= @now::timestamptz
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
WHERE cr.user_id = @user_id AND s.stage NOT IN ('locked', 'done') AND cr.is_primary AND cr.progress <> 'done';

-- NextReviewAt: when the next reviewable concept (see ReviewQueueSize)
-- becomes due; no rows when none is scheduled.
-- name: NextReviewAt :one
SELECT m.due FROM concept_mastery m
WHERE m.user_id = @user_id AND m.stage <> 'done' AND m.due > @now::timestamptz
  AND EXISTS (
    SELECT 1 FROM questions q
    WHERE q.concept_id = m.concept_id AND q.status = 'active' AND q.format IN ('single', 'multi')
  )
ORDER BY m.due
LIMIT 1;

-- DescendantCounts: how many concepts transitively depend on each concept.
-- name: DescendantCounts :many
WITH RECURSIVE d(root, id) AS (
    SELECT e.prereq_id, e.concept_id FROM concept_edges e WHERE e.user_id = @user_id
    UNION
    SELECT d.root, e.concept_id FROM d JOIN concept_edges e ON e.prereq_id = d.id
    WHERE e.user_id = @user_id
)
SELECT root AS concept_id, count(DISTINCT id)::integer AS descendants FROM d GROUP BY root;

-- RecentLessonAreas: areas of the most recently completed lessons, newest first.
-- name: RecentLessonAreas :many
SELECT area_id::bigint FROM study_sessions
WHERE user_id = @user_id AND mode = 'lesson' AND completed_at IS NOT NULL AND area_id IS NOT NULL
ORDER BY completed_at DESC
LIMIT @lim;

-- name: CreateLessonSession :one
INSERT INTO study_sessions (user_id, mode, category, minutes, concept_id, resource_id, area_id)
VALUES (@user_id, 'lesson', @category, @minutes, @concept_id, @resource_id, @area_id)
RETURNING *;

-- name: CreateReviewSession :one
INSERT INTO study_sessions (user_id, mode) VALUES (@user_id, 'review') RETURNING *;

-- name: GetSession :one
SELECT * FROM study_sessions WHERE user_id = @user_id AND id = @id;

-- name: CompleteSession :one
UPDATE study_sessions SET completed_at = now()
WHERE user_id = @user_id AND id = @id AND completed_at IS NULL
RETURNING *;

-- name: SetResourceProgress :exec
UPDATE concept_resources SET
    progress = @progress,
    completed_at = CASE WHEN @progress = 'done' THEN now() ELSE completed_at END
WHERE user_id = @user_id AND concept_id = @concept_id AND resource_id = @resource_id;

-- name: GetConceptResource :one
SELECT cr.concept_id, cr.segment, cr.minutes AS segment_minutes, cr.is_primary, cr.progress,
       sqlc.embed(r)
FROM concept_resources cr
JOIN resources r ON r.id = cr.resource_id
WHERE cr.user_id = @user_id AND cr.concept_id = @concept_id AND cr.resource_id = @resource_id;

-- PostLessonQuestions: up to n active questions, recall first, otherwise random.
-- name: PostLessonQuestions :many
SELECT * FROM questions
WHERE user_id = @user_id AND concept_id = @concept_id AND status = 'active'
ORDER BY (level = 'recall') DESC, random()
LIMIT @lim;

-- LockSession: GetSession with a row lock, held until the transaction ends.
-- name: LockSession :one
SELECT * FROM study_sessions WHERE user_id = @user_id AND id = @id FOR UPDATE;

-- name: DeleteSession :exec
DELETE FROM study_sessions WHERE user_id = @user_id AND id = @id;

-- OtherOpenLessons: whether another unfinished lesson session (other than
-- the given one) is on the same concept resource, i.e. it was in progress
-- before this pick.
-- name: OtherOpenLessons :one
SELECT EXISTS (
    SELECT 1 FROM study_sessions
    WHERE user_id = @user_id AND mode = 'lesson' AND completed_at IS NULL AND id <> @id::bigint
      AND concept_id = @concept_id::bigint AND resource_id = @resource_id::bigint
) AS open;
