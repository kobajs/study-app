-- name: GetMastery :one
SELECT * FROM concept_mastery WHERE concept_id = $1;

-- name: UpsertMastery :one
INSERT INTO concept_mastery (
    concept_id, stage, fsrs_state, stability, difficulty, scheduled_days,
    reps, lapses, remaining_steps, due, last_review, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, now())
ON CONFLICT (concept_id) DO UPDATE SET
    stage = EXCLUDED.stage, fsrs_state = EXCLUDED.fsrs_state,
    stability = EXCLUDED.stability, difficulty = EXCLUDED.difficulty,
    scheduled_days = EXCLUDED.scheduled_days, reps = EXCLUDED.reps,
    lapses = EXCLUDED.lapses, remaining_steps = EXCLUDED.remaining_steps,
    due = EXCLUDED.due, last_review = EXCLUDED.last_review, updated_at = now()
RETURNING *;

-- name: CreateAttempt :one
INSERT INTO attempts (question_id, session_id, context, answer, score, fsrs_rating)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;
