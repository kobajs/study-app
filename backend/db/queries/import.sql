-- Lookups for the catalog import. Names match case-insensitively.

-- name: FindAreaByName :one
SELECT * FROM areas WHERE lower(name) = lower(sqlc.arg(name)) ORDER BY id LIMIT 1;

-- name: FindConceptByName :one
SELECT * FROM concepts WHERE area_id = sqlc.arg(area_id) AND lower(name) = lower(sqlc.arg(name)) ORDER BY id LIMIT 1;

-- FindConceptsByNameAnyArea: for prerequisites named without an area.
-- name: FindConceptsByNameAnyArea :many
SELECT * FROM concepts WHERE lower(name) = lower(sqlc.arg(name)) ORDER BY id;

-- name: FindResourceByURL :one
SELECT * FROM resources WHERE url = $1 ORDER BY id LIMIT 1;

-- name: FindResourceByTitle :one
SELECT * FROM resources WHERE lower(title) = lower(sqlc.arg(title)) AND kind = sqlc.arg(kind) ORDER BY id LIMIT 1;

-- name: FindConceptResource :one
SELECT * FROM concept_resources WHERE concept_id = $1 AND resource_id = $2;

-- name: FindEdge :one
SELECT * FROM concept_edges WHERE concept_id = $1 AND prereq_id = $2;

-- name: FindQuestionByPrompt :one
SELECT * FROM questions WHERE concept_id = sqlc.arg(concept_id) AND lower(prompt) = lower(sqlc.arg(prompt)) ORDER BY id LIMIT 1;
