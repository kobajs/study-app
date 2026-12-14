-- name: ListConcepts :many
SELECT c.*, s.stage, s.due
FROM concepts c
JOIN concept_status s ON s.concept_id = c.id
WHERE c.user_id = @user_id
  AND (sqlc.narg('area_id')::bigint IS NULL OR c.area_id = sqlc.narg('area_id'))
ORDER BY c.area_id, c.name;

-- name: GetConcept :one
SELECT c.*, s.stage, s.due
FROM concepts c
JOIN concept_status s ON s.concept_id = c.id
WHERE c.user_id = @user_id AND c.id = @id;

-- name: CreateConcept :one
INSERT INTO concepts (user_id, area_id, name, description)
VALUES (@user_id, @area_id, @name, @description)
RETURNING *;

-- name: UpdateConcept :one
UPDATE concepts SET
    area_id     = COALESCE(sqlc.narg('area_id'), area_id),
    name        = COALESCE(sqlc.narg('name'), name),
    description = COALESCE(sqlc.narg('description'), description)
WHERE user_id = @user_id AND id = @id
RETURNING *;

-- name: DeleteConcept :execrows
DELETE FROM concepts WHERE user_id = @user_id AND id = @id;

-- name: ListPrerequisites :many
SELECT e.prereq_id, e.kind, c.name AS prereq_name, s.stage AS prereq_stage
FROM concept_edges e
JOIN concepts c ON c.id = e.prereq_id
JOIN concept_status s ON s.concept_id = e.prereq_id
WHERE e.user_id = @user_id AND e.concept_id = @concept_id
ORDER BY c.name;

-- WouldCreateCycle: true if prereq_id already (transitively) depends on concept_id.
-- name: WouldCreateCycle :one
WITH RECURSIVE deps(id) AS (
    SELECT e.prereq_id FROM concept_edges e
    WHERE e.user_id = @user_id AND e.concept_id = @prereq_id::bigint
    UNION
    SELECT e.prereq_id FROM concept_edges e JOIN deps d ON e.concept_id = d.id
    WHERE e.user_id = @user_id
)
SELECT EXISTS (SELECT 1 FROM deps WHERE id = @concept_id::bigint) AS cycle;

-- name: UpsertEdge :one
INSERT INTO concept_edges (user_id, concept_id, prereq_id, kind) VALUES (@user_id, @concept_id, @prereq_id, @kind)
ON CONFLICT (concept_id, prereq_id) DO UPDATE SET kind = EXCLUDED.kind
RETURNING *;

-- name: DeleteEdge :execrows
DELETE FROM concept_edges WHERE user_id = @user_id AND concept_id = @concept_id AND prereq_id = @prereq_id;
