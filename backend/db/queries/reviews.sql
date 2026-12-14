-- OpenReviewSession: the latest unfinished review session with activity
-- (its start or its last answer) after active_since, to resume it.
-- name: OpenReviewSession :one
SELECT s.* FROM study_sessions s
WHERE s.user_id = @user_id AND s.mode = 'review' AND s.completed_at IS NULL
  AND GREATEST(s.started_at, (SELECT max(a.created_at) FROM attempts a WHERE a.session_id = s.id))
      > @active_since::timestamptz
ORDER BY s.started_at DESC
LIMIT 1;

-- ReviewQuestions: one active select question per due concept not yet
-- answered in the session. The question level follows the stage (learning →
-- recall, firm → tradeoff, mastered → scenario); any level is used when no
-- question matches. The tie-break is stable within a session, so reloading
-- the queue returns the same questions.
-- name: ReviewQuestions :many
SELECT DISTINCT ON (q.concept_id) q.*
FROM concept_mastery m
JOIN questions q ON q.concept_id = m.concept_id
WHERE m.user_id = @user_id AND m.stage <> 'done' AND m.due <= @now::timestamptz
  AND q.status = 'active' AND q.format IN ('single', 'multi')
  AND NOT EXISTS (
    SELECT 1 FROM attempts a JOIN questions aq ON aq.id = a.question_id
    WHERE a.session_id = @session_id::bigint AND aq.concept_id = m.concept_id
  )
ORDER BY q.concept_id,
         (q.level = CASE m.stage WHEN 'learning' THEN 'recall' WHEN 'firm' THEN 'tradeoff' ELSE 'scenario' END) DESC,
         md5(@session_id::bigint::text || ':' || q.id::text);
