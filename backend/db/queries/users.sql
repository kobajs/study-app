-- name: GetUser :one
SELECT * FROM users WHERE id = @id;

-- InsertUser returns no row when the user already exists (a concurrent
-- first request created it).
-- name: InsertUser :one
INSERT INTO users (id, email, role, status) VALUES (@id, @email, @role, @status)
ON CONFLICT (id) DO NOTHING
RETURNING *;

-- name: CreateTrack :exec
INSERT INTO tracks (user_id, name) VALUES (@user_id, @name);

-- name: ListUsers :many
SELECT * FROM users ORDER BY created_at, id;

-- name: SetUserStatus :one
UPDATE users SET status = @status WHERE id = @id RETURNING *;

-- TakeAICall counts one AI request for the user on now's UTC day and
-- returns the day's count including it, atomically, so parallel requests
-- cannot all pass the quota.
-- name: TakeAICall :one
INSERT INTO ai_usage (user_id, day, calls)
SELECT @user_id, timezone('UTC', @now::timestamptz)::date, 1
ON CONFLICT (user_id, day) DO UPDATE SET calls = ai_usage.calls + 1
RETURNING calls;

