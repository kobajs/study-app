-- name: ListQuestions :many
SELECT * FROM questions
WHERE user_id = @user_id
  AND (sqlc.narg('concept_id')::bigint IS NULL OR concept_id = sqlc.narg('concept_id'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
ORDER BY created_at DESC;

-- name: GetQuestion :one
SELECT * FROM questions WHERE user_id = @user_id AND id = @id;

-- name: CreateQuestion :one
INSERT INTO questions (user_id, concept_id, level, format, prompt, options, correct_options, explanation, origin, status)
VALUES (@user_id, @concept_id, @level, @format, @prompt, @options, @correct_options, @explanation, @origin, @status)
RETURNING *;

-- name: UpdateQuestion :one
UPDATE questions SET
    status          = COALESCE(sqlc.narg('status'), status),
    level           = COALESCE(sqlc.narg('level'), level),
    format          = COALESCE(sqlc.narg('format'), format),
    prompt          = COALESCE(sqlc.narg('prompt'), prompt),
    options         = COALESCE(sqlc.narg('options'), options),
    correct_options = COALESCE(sqlc.narg('correct_options'), correct_options),
    explanation     = CASE WHEN sqlc.arg('set_explanation')::bool THEN sqlc.narg('explanation') ELSE explanation END
WHERE user_id = @user_id AND id = @id
RETURNING *;

-- name: DeleteQuestion :execrows
DELETE FROM questions WHERE user_id = @user_id AND id = @id;
