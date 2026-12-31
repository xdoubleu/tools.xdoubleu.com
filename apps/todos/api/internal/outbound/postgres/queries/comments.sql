-- name: CanAccessTask :one
SELECT EXISTS(
	SELECT 1 FROM todos.tasks AS t
	LEFT JOIN todos.projects AS p ON t.project_id = p.id
	WHERE t.id = sqlc.arg('task_id')::uuid
		AND (
			t.owner_user_id = sqlc.arg('owner')::text
			OR (
				p.id IS NOT NULL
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
		)
);

-- name: ListComments :many
SELECT
id::text,
task_id::text,
author,
body,
created_at
FROM todos.comments
WHERE task_id = sqlc.arg('task_id')::uuid
ORDER BY created_at, id;

-- name: AddComment :one
INSERT INTO todos.comments (owner_user_id, task_id, author, body)
SELECT
	sqlc.arg('owner')::text AS owner_user_id,
	t.id AS task_id,
	sqlc.arg('author')::text AS author,
	sqlc.arg('body')::text AS body
FROM todos.tasks AS t
LEFT JOIN todos.projects AS p ON t.project_id = p.id
WHERE t.id = sqlc.arg('task_id')::uuid
	AND (
		t.owner_user_id = sqlc.arg('owner')::text
		OR (
			p.id IS NOT NULL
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
	)
RETURNING id::text, task_id::text, author, body, created_at;
