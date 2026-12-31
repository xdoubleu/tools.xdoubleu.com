-- name: ListRules :many
SELECT
    r.id::text AS id,
    r.name,
    r.enabled,
    r.match_source,
    r.match_rule,
    r.match_severity,
    r.destination,
    r.section,
    r.labels,
    r.priority,
    r.created_at,
    r.updated_at,
    COALESCE(r.todos_hook_id::text, '')::text AS todos_hook_id
FROM alerts.rules AS r
ORDER BY r.created_at, r.id;

-- name: ListEnabledRules :many
SELECT
    r.id::text AS id,
    r.name,
    r.enabled,
    r.match_source,
    r.match_rule,
    r.match_severity,
    r.destination,
    r.section,
    r.labels,
    r.priority,
    r.created_at,
    r.updated_at,
    COALESCE(r.todos_hook_id::text, '')::text AS todos_hook_id
FROM alerts.rules AS r
WHERE r.enabled
ORDER BY r.created_at, r.id;

-- name: GetRule :one
SELECT
    r.id::text AS id,
    r.name,
    r.enabled,
    r.match_source,
    r.match_rule,
    r.match_severity,
    r.destination,
    r.section,
    r.labels,
    r.priority,
    r.created_at,
    r.updated_at,
    COALESCE(r.todos_hook_id::text, '')::text AS todos_hook_id
FROM alerts.rules AS r
WHERE r.id = sqlc.arg('id')::uuid;

-- name: CreateRule :one
INSERT INTO alerts.rules AS r (
    id, name, enabled, match_source, match_rule, match_severity,
    destination, todos_hook_id, section, labels, priority
)
VALUES (
    COALESCE(sqlc.narg('id')::uuid, GEN_RANDOM_UUID()),
    sqlc.arg('name'),
    sqlc.arg('enabled'),
    sqlc.arg('match_source'),
    sqlc.arg('match_rule'),
    sqlc.arg('match_severity'),
    sqlc.arg('destination'),
    sqlc.arg('todos_hook_id'),
    sqlc.arg('section'),
    sqlc.arg('labels'),
    sqlc.arg('priority')
)
ON CONFLICT (id) DO UPDATE SET id = excluded.id
RETURNING
    r.id::text AS id,
    r.name,
    r.enabled,
    r.match_source,
    r.match_rule,
    r.match_severity,
    r.destination,
    r.section,
    r.labels,
    r.priority,
    r.created_at,
    r.updated_at,
    COALESCE(r.todos_hook_id::text, '')::text AS todos_hook_id;

-- name: UpdateRule :one
UPDATE alerts.rules AS r SET
    name = sqlc.arg('name'),
    enabled = sqlc.arg('enabled'),
    match_source = sqlc.arg('match_source'),
    match_rule = sqlc.arg('match_rule'),
    match_severity = sqlc.arg('match_severity'),
    destination = sqlc.arg('destination'),
    todos_hook_id = sqlc.arg('todos_hook_id'),
    section = sqlc.arg('section'),
    labels = sqlc.arg('labels'),
    priority = sqlc.arg('priority'),
    updated_at = NOW()
WHERE r.id = sqlc.arg('id')::uuid
RETURNING
    r.id::text AS id,
    r.name,
    r.enabled,
    r.match_source,
    r.match_rule,
    r.match_severity,
    r.destination,
    r.section,
    r.labels,
    r.priority,
    r.created_at,
    r.updated_at,
    COALESCE(r.todos_hook_id::text, '')::text AS todos_hook_id;

-- name: DeleteRule :execrows
DELETE FROM alerts.rules
WHERE id = sqlc.arg('id')::uuid;
