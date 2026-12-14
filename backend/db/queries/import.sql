-- Lookups for the catalog import, within the caller's catalog. Names match
-- case-insensitively.

-- name: FindAreaByName :one
SELECT * FROM areas WHERE user_id = @user_id AND lower(name) = lower(@name) ORDER BY id LIMIT 1;

-- name: FindConceptByName :one
SELECT * FROM concepts
WHERE user_id = @user_id AND area_id = @area_id AND lower(name) = lower(@name)
ORDER BY id LIMIT 1;

-- FindConceptsByNameAnyArea: for prerequisites named without an area.
-- name: FindConceptsByNameAnyArea :many
SELECT * FROM concepts WHERE user_id = @user_id AND lower(name) = lower(@name) ORDER BY id;

-- name: FindResourceByURL :one
SELECT * FROM resources WHERE user_id = @user_id AND url = @url ORDER BY id LIMIT 1;

-- name: FindResourceByTitle :one
SELECT * FROM resources
WHERE user_id = @user_id AND lower(title) = lower(@title) AND kind = @kind
ORDER BY id LIMIT 1;

-- name: FindConceptResource :one
SELECT * FROM concept_resources WHERE user_id = @user_id AND concept_id = @concept_id AND resource_id = @resource_id;

-- name: FindEdge :one
SELECT * FROM concept_edges WHERE user_id = @user_id AND concept_id = @concept_id AND prereq_id = @prereq_id;

-- name: QuestionHasAttempts :one
SELECT EXISTS (SELECT 1 FROM attempts WHERE user_id = @user_id AND question_id = @question_id);
