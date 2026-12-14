-- name: ListResources :many
SELECT * FROM resources
WHERE user_id = @user_id AND (sqlc.narg('kind')::text IS NULL OR kind = sqlc.narg('kind'))
ORDER BY created_at DESC;

-- name: GetResource :one
SELECT * FROM resources WHERE user_id = @user_id AND id = @id;

-- name: CreateResource :one
INSERT INTO resources (user_id, title, url, kind, minutes) VALUES (@user_id, @title, @url, @kind, @minutes) RETURNING *;

-- url/minutes: set_* tells "leave as is" apart from "clear (null)".
-- name: UpdateResource :one
UPDATE resources SET
    title   = COALESCE(sqlc.narg('title'), title),
    kind    = COALESCE(sqlc.narg('kind'), kind),
    url     = CASE WHEN sqlc.arg('set_url')::bool THEN sqlc.narg('url') ELSE url END,
    minutes = CASE WHEN sqlc.arg('set_minutes')::bool THEN sqlc.narg('minutes') ELSE minutes END
WHERE user_id = @user_id AND id = @id
RETURNING *;

-- name: DeleteResource :execrows
DELETE FROM resources WHERE user_id = @user_id AND id = @id;

-- name: ListConceptResources :many
SELECT cr.concept_id, cr.segment, cr.minutes AS segment_minutes, cr.is_primary, cr.progress,
       sqlc.embed(r)
FROM concept_resources cr
JOIN resources r ON r.id = cr.resource_id
WHERE cr.user_id = @user_id AND cr.concept_id = @concept_id
ORDER BY cr.is_primary DESC, r.title;

-- name: UpsertConceptResource :one
INSERT INTO concept_resources (user_id, concept_id, resource_id, segment, minutes, is_primary)
VALUES (@user_id, @concept_id, @resource_id, @segment, @minutes, @is_primary)
ON CONFLICT (concept_id, resource_id) DO UPDATE SET
    segment = EXCLUDED.segment, minutes = EXCLUDED.minutes, is_primary = EXCLUDED.is_primary
RETURNING *;

-- name: DeleteConceptResource :execrows
DELETE FROM concept_resources WHERE user_id = @user_id AND concept_id = @concept_id AND resource_id = @resource_id;
