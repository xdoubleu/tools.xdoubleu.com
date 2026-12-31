-- name: ListSections :many
SELECT
s.id::text,
s.project_id::text,
s.name,
s.position
FROM todos.sections AS s
INNER JOIN todos.projects AS p ON s.project_id = p.id
WHERE (
	p.owner_user_id = sqlc.arg('owner')::text
	OR sqlc.arg('admin')::boolean
	OR EXISTS (
		SELECT 1 FROM todos.project_shares AS ps
		WHERE ps.project_id = p.id
			AND ps.group_name = ANY(sqlc.arg('groups')::text[])
	)
)
	AND (
		sqlc.narg('project_id')::uuid IS NULL
		OR s.project_id = sqlc.narg('project_id')::uuid
	)
ORDER BY s.position, s.created_at, s.id;

-- name: GetSection :one
SELECT
s.id::text,
s.project_id::text,
s.name,
s.position
FROM todos.sections AS s
INNER JOIN todos.projects AS p ON s.project_id = p.id
WHERE s.id = sqlc.arg('id')::uuid
	AND (
		p.owner_user_id = sqlc.arg('owner')::text
		OR sqlc.arg('admin')::boolean
		OR EXISTS (
			SELECT 1 FROM todos.project_shares AS ps
			WHERE ps.project_id = p.id
				AND ps.group_name = ANY(sqlc.arg('groups')::text[])
		)
	);

-- name: CreateSection :one
INSERT INTO todos.sections AS s (
	id, owner_user_id, project_id, name, position
)
SELECT
	COALESCE(sqlc.narg('new_id')::uuid, GEN_RANDOM_UUID()) AS id,
	sqlc.arg('owner')::text AS owner_user_id,
	p.id AS project_id,
	sqlc.arg('name')::text AS name,
	sqlc.arg('position')::int AS position
FROM todos.projects AS p
WHERE p.id = sqlc.arg('project_id')::uuid
	AND (
		p.owner_user_id = sqlc.arg('owner')::text
		OR sqlc.arg('admin')::boolean
		OR EXISTS (
			SELECT 1 FROM todos.project_shares AS ps
			WHERE ps.project_id = p.id
				AND ps.group_name = ANY(sqlc.arg('groups')::text[])
		)
	)
ON CONFLICT (id) DO UPDATE SET id = excluded.id
	WHERE s.owner_user_id = excluded.owner_user_id
RETURNING id::text, project_id::text, name, position;

-- name: UpdateSection :one
UPDATE todos.sections AS s
SET name = sqlc.arg('name')::text, position = sqlc.arg('position')::int
WHERE s.id = sqlc.arg('id')::uuid
	AND EXISTS (
		SELECT 1 FROM todos.projects AS p
		WHERE p.id = s.project_id
			AND (
				p.owner_user_id = sqlc.arg('owner')::text
				OR sqlc.arg('admin')::boolean
				OR EXISTS (
					SELECT 1 FROM todos.project_shares AS ps
					WHERE ps.project_id = p.id
						AND ps.group_name = ANY(sqlc.arg('groups')::text[])
				)
			)
	)
RETURNING s.id::text, s.project_id::text, s.name, s.position;

-- name: DeleteSection :execrows
DELETE FROM todos.sections AS s
WHERE s.id = sqlc.arg('id')::uuid
	AND EXISTS (
		SELECT 1 FROM todos.projects AS p
		WHERE p.id = s.project_id
			AND (
				p.owner_user_id = sqlc.arg('owner')::text
				OR sqlc.arg('admin')::boolean
				OR EXISTS (
					SELECT 1 FROM todos.project_shares AS ps
					WHERE ps.project_id = p.id
						AND ps.group_name = ANY(sqlc.arg('groups')::text[])
				)
			)
	);
