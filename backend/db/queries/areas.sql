-- Every query takes the caller's user_id: another user's row is not found.

-- name: ListAreas :many
SELECT * FROM areas WHERE user_id = @user_id ORDER BY name;

-- name: GetArea :one
SELECT * FROM areas WHERE user_id = @user_id AND id = @id;

-- CreateArea puts the area in the user's first track.
-- name: CreateArea :one
INSERT INTO areas (user_id, track_id, name, weight)
VALUES (
    @user_id,
    (SELECT t.id FROM tracks t WHERE t.user_id = @user_id ORDER BY t.id LIMIT 1),
    @name, @weight
)
RETURNING *;

-- name: UpdateArea :one
UPDATE areas SET
    name   = COALESCE(sqlc.narg('name'), name),
    weight = COALESCE(sqlc.narg('weight'), weight)
WHERE user_id = @user_id AND id = @id
RETURNING *;

-- name: DeleteArea :execrows
DELETE FROM areas WHERE user_id = @user_id AND id = @id;
