-- name: ListWebhooks :many
SELECT
id::text,
owner_user_id,
project_id::text,
name,
created_at
FROM todos.webhooks
WHERE owner_user_id = sqlc.arg('owner')::text
	AND (
		sqlc.narg('project_id')::uuid IS NULL
		OR project_id = sqlc.narg('project_id')::uuid
	)
ORDER BY created_at, id;

-- name: CreateWebhook :one
INSERT INTO todos.webhooks (id, owner_user_id, project_id, name)
SELECT
	gen_random_uuid() AS id,
	sqlc.arg('owner')::text AS owner_user_id,
	p.id AS project_id,
	sqlc.arg('name')::text AS name
FROM todos.projects AS p
WHERE p.id = sqlc.arg('project_id')::uuid
	AND p.owner_user_id = sqlc.arg('owner')::text
RETURNING id::text, owner_user_id, project_id::text, name, created_at;

-- name: UpdateWebhook :one
UPDATE todos.webhooks
SET name = sqlc.arg('name')::text
WHERE id = sqlc.arg('id')::uuid
	AND owner_user_id = sqlc.arg('owner')::text
RETURNING id::text, owner_user_id, project_id::text, name, created_at;

-- name: DeleteWebhook :execrows
DELETE FROM todos.webhooks
WHERE id = sqlc.arg('id')::uuid
	AND owner_user_id = sqlc.arg('owner')::text;

-- name: GetWebhook :one
SELECT
id::text,
owner_user_id,
project_id::text,
name,
created_at
FROM todos.webhooks
WHERE id = sqlc.arg('id')::uuid
	AND owner_user_id = sqlc.arg('owner')::text;
