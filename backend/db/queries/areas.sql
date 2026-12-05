-- name: ListAreas :many
SELECT * FROM areas ORDER BY name;

-- name: GetArea :one
SELECT * FROM areas WHERE id = $1;

-- name: CreateArea :one
INSERT INTO areas (name, weight) VALUES ($1, $2) RETURNING *;

-- name: UpdateArea :one
UPDATE areas SET
    name   = COALESCE(sqlc.narg('name'), name),
    weight = COALESCE(sqlc.narg('weight'), weight)
WHERE id = $1
RETURNING *;

-- name: DeleteArea :execrows
DELETE FROM areas WHERE id = $1;
