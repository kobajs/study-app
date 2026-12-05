-- name: ListResources :many
SELECT * FROM resources
WHERE sqlc.narg('kind')::text IS NULL OR kind = sqlc.narg('kind')
ORDER BY created_at DESC;

-- name: GetResource :one
SELECT * FROM resources WHERE id = $1;

-- name: CreateResource :one
INSERT INTO resources (title, url, kind, minutes) VALUES ($1, $2, $3, $4) RETURNING *;

-- url/minutes: set_* tells "leave as is" apart from "clear (null)".
-- name: UpdateResource :one
UPDATE resources SET
    title   = COALESCE(sqlc.narg('title'), title),
    kind    = COALESCE(sqlc.narg('kind'), kind),
    url     = CASE WHEN sqlc.arg('set_url')::bool THEN sqlc.narg('url') ELSE url END,
    minutes = CASE WHEN sqlc.arg('set_minutes')::bool THEN sqlc.narg('minutes') ELSE minutes END
WHERE id = $1
RETURNING *;

-- name: DeleteResource :execrows
DELETE FROM resources WHERE id = $1;

-- name: ListConceptResources :many
SELECT cr.concept_id, cr.segment, cr.minutes AS segment_minutes, cr.is_primary, cr.progress,
       sqlc.embed(r)
FROM concept_resources cr
JOIN resources r ON r.id = cr.resource_id
WHERE cr.concept_id = $1
ORDER BY cr.is_primary DESC, r.title;

-- name: UpsertConceptResource :one
INSERT INTO concept_resources (concept_id, resource_id, segment, minutes, is_primary)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (concept_id, resource_id) DO UPDATE SET
    segment = EXCLUDED.segment, minutes = EXCLUDED.minutes, is_primary = EXCLUDED.is_primary
RETURNING *;

-- name: DeleteConceptResource :execrows
DELETE FROM concept_resources WHERE concept_id = $1 AND resource_id = $2;
