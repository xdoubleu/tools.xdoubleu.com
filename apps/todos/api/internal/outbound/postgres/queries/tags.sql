-- name: ListProjects :many
SELECT
p.id::text,
p.name,
p.color,
p.locked
FROM todos.projects AS p
WHERE (
	p.owner_user_id = sqlc.arg('owner')::text
	OR sqlc.arg('admin')::boolean
	OR EXISTS (
		SELECT 1 FROM todos.project_shares AS ps
		WHERE ps.project_id = p.id
			AND ps.group_name = ANY(sqlc.arg('groups')::text[])
	)
)
ORDER BY LOWER(p.name), p.created_at;

-- name: GetProject :one
SELECT
p.id::text,
p.name,
p.color,
p.locked
FROM todos.projects AS p
WHERE p.id = sqlc.arg('id')::uuid
	AND (
		p.owner_user_id = sqlc.arg('owner')::text
		OR sqlc.arg('admin')::boolean
		OR EXISTS (
			SELECT 1 FROM todos.project_shares AS ps
			WHERE ps.project_id = p.id
				AND ps.group_name = ANY(sqlc.arg('groups')::text[])
		)
	);

-- name: CreateProject :one
INSERT INTO todos.projects AS p (id, owner_user_id, name, color, locked)
VALUES (
	COALESCE(sqlc.narg('new_id')::uuid, GEN_RANDOM_UUID()),
	sqlc.arg('owner')::text,
	sqlc.arg('name')::text,
	sqlc.arg('color')::text,
	sqlc.arg('locked')::boolean
)
ON CONFLICT (id) DO UPDATE SET id = excluded.id
	WHERE p.owner_user_id = excluded.owner_user_id
RETURNING id::text, name, color, locked;

-- name: UpdateProject :one
UPDATE todos.projects AS p
SET name = sqlc.arg('name')::text, color = sqlc.arg('color')::text
WHERE p.id = sqlc.arg('id')::uuid
	AND (
		p.owner_user_id = sqlc.arg('owner')::text
		OR sqlc.arg('admin')::boolean
		OR EXISTS (
			SELECT 1 FROM todos.project_shares AS ps
			WHERE ps.project_id = p.id
				AND ps.group_name = ANY(sqlc.arg('groups')::text[])
		)
	)
RETURNING p.id::text, p.name, p.color, p.locked;

-- name: DeleteProject :execrows
DELETE FROM todos.projects AS p
WHERE p.id = sqlc.arg('id')::uuid
	AND NOT p.locked
	AND (
		p.owner_user_id = sqlc.arg('owner')::text
		OR sqlc.arg('admin')::boolean
		OR EXISTS (
			SELECT 1 FROM todos.project_shares AS ps
			WHERE ps.project_id = p.id
				AND ps.group_name = ANY(sqlc.arg('groups')::text[])
		)
	);

-- name: ListLabels :many
SELECT
l.id::text AS id,
l.name,
l.color
FROM todos.labels AS l
WHERE l.owner_user_id = sqlc.arg('owner')::text
	OR EXISTS (
		SELECT 1 FROM todos.projects AS p
		WHERE p.owner_user_id = l.owner_user_id
			AND (
				sqlc.arg('admin')::boolean
				OR EXISTS (
					SELECT 1 FROM todos.project_shares AS ps
					WHERE ps.project_id = p.id
						AND ps.group_name = ANY(sqlc.arg('groups')::text[])
				)
			)
	)
ORDER BY LOWER(l.name), l.created_at;

-- name: CreateLabel :one
INSERT INTO todos.labels AS l (id, owner_user_id, name, color)
VALUES (
	COALESCE(sqlc.narg('new_id')::uuid, GEN_RANDOM_UUID()),
	sqlc.arg('owner')::text,
	sqlc.arg('name')::text,
	sqlc.arg('color')::text
)
ON CONFLICT (id) DO UPDATE SET id = excluded.id
	WHERE l.owner_user_id = excluded.owner_user_id
RETURNING id::text, name, color;

-- name: UpdateLabel :one
UPDATE todos.labels AS l
SET name = sqlc.arg('name')::text, color = sqlc.arg('color')::text
WHERE l.id = sqlc.arg('id')::uuid
	AND l.owner_user_id = sqlc.arg('owner')::text
RETURNING l.id::text, l.name, l.color;

-- name: DeleteLabel :execrows
DELETE FROM todos.labels AS l
WHERE l.id = sqlc.arg('id')::uuid
	AND l.owner_user_id = sqlc.arg('owner')::text;
