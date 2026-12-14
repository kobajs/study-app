-- name: GetMastery :one
SELECT * FROM concept_mastery WHERE user_id = @user_id AND concept_id = @concept_id;

-- name: UpsertMastery :one
INSERT INTO concept_mastery (
    user_id, concept_id, stage, fsrs_state, stability, difficulty, scheduled_days,
    reps, lapses, remaining_steps, due, last_review, updated_at
) VALUES (
    @user_id, @concept_id, @stage, @fsrs_state, @stability, @difficulty, @scheduled_days,
    @reps, @lapses, @remaining_steps, @due, @last_review, now()
)
ON CONFLICT (concept_id) DO UPDATE SET
    stage = EXCLUDED.stage, fsrs_state = EXCLUDED.fsrs_state,
    stability = EXCLUDED.stability, difficulty = EXCLUDED.difficulty,
    scheduled_days = EXCLUDED.scheduled_days, reps = EXCLUDED.reps,
    lapses = EXCLUDED.lapses, remaining_steps = EXCLUDED.remaining_steps,
    due = EXCLUDED.due, last_review = EXCLUDED.last_review, updated_at = now()
WHERE concept_mastery.user_id = EXCLUDED.user_id
RETURNING *;

-- name: CreateAttempt :one
INSERT INTO attempts (user_id, question_id, session_id, context, answer, score, fsrs_rating)
VALUES (@user_id, @question_id, @session_id, @context, @answer, @score, @fsrs_rating)
RETURNING *;

-- ConceptAnsweredInSession: whether the session already has an attempt for
-- any question of this concept (one answer per concept per session).
-- name: ConceptAnsweredInSession :one
SELECT EXISTS (
    SELECT 1 FROM attempts a JOIN questions q ON q.id = a.question_id
    WHERE a.user_id = @user_id AND a.session_id = @session_id AND q.concept_id = @concept_id
) AS answered;
