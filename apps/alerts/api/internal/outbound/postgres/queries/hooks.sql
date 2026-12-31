-- name: ListTodoHooks :many
SELECT
id::text,
name,
url,
created_at
FROM alerts.todos_hooks
ORDER BY created_at, id;

-- name: GetTodoHook :one
SELECT
id::text,
name,
url,
created_at
FROM alerts.todos_hooks
WHERE id = sqlc.arg('id')::uuid;

-- name: TodoHookExists :one
SELECT EXISTS(SELECT 1 FROM alerts.todos_hooks
WHERE id = sqlc.arg('id')::uuid);

-- name: CreateTodoHook :one
INSERT INTO alerts.todos_hooks AS h (id, name, url)
VALUES (
    COALESCE(sqlc.narg('id')::uuid, GEN_RANDOM_UUID()),
    sqlc.arg('name'),
    sqlc.arg('url')
)
ON CONFLICT (id) DO UPDATE SET id = excluded.id
RETURNING id::text, name, url, created_at;

-- name: UpdateTodoHook :one
UPDATE alerts.todos_hooks AS h SET
    name = sqlc.arg('name'),
    url = sqlc.arg('url')
WHERE h.id = sqlc.arg('id')::uuid
RETURNING id::text, name, url, created_at;

-- name: EnsureTodoHook :one
INSERT INTO alerts.todos_hooks AS h (id, name, url)
VALUES (sqlc.arg('id')::uuid, sqlc.arg('name'), sqlc.arg('url'))
ON CONFLICT (id) DO UPDATE SET
    name = excluded.name,
    url = excluded.url
RETURNING id::text, name, url, created_at;

-- name: DeleteTodoHook :execrows
DELETE FROM alerts.todos_hooks
WHERE id = sqlc.arg('id')::uuid;
