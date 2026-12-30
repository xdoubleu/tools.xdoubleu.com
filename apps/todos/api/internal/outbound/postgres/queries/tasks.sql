-- name: ListTasks :many
SELECT
	t.id::text,
t.number,
t.title,
	t.description,
	t.due_date::date AS due_date,
t.priority,
	t.deadline::date AS deadline,
t.recur_rule,
	COALESCE(t.project_id::text, '')::text AS project_id,
	COALESCE(t.section_id::text, '')::text AS section_id,
(t.completed_at IS NOT NULL)::boolean AS done
FROM todos.tasks AS t
WHERE t.owner_user_id = sqlc.arg('owner')::text
	AND (
	    sqlc.narg('project_id')::uuid IS NULL
	    OR t.project_id = sqlc.narg('project_id')
	)
	AND (sqlc.narg('label_id')::uuid IS NULL OR EXISTS (
		SELECT 1 FROM todos.task_labels AS tl
		WHERE tl.task_id = t.id AND tl.label_id = sqlc.narg('label_id')
	))
	AND CASE sqlc.arg('view')::text
		WHEN 'inbox' THEN t.completed_at IS NULL AND t.project_id IS NULL
		WHEN
		    'today'
		    THEN t.completed_at IS NULL AND t.due_date <= sqlc.arg('today')::date
		WHEN
		    'upcoming'
		    THEN t.completed_at IS NULL AND t.due_date > sqlc.arg('today')::date
		WHEN 'done' THEN t.completed_at IS NOT NULL
		ELSE t.completed_at IS NULL
	END
ORDER BY t.completed_at DESC NULLS LAST, t.priority DESC,
	t.due_date ASC NULLS LAST, t.created_at ASC, t.id ASC;

-- name: GetTask :many
SELECT
	t.id::text,
t.number,
t.title,
	t.description,
	t.due_date::date AS due_date,
t.priority,
	t.deadline::date AS deadline,
t.recur_rule,
	COALESCE(t.project_id::text, '')::text AS project_id,
	COALESCE(t.section_id::text, '')::text AS section_id,
(t.completed_at IS NOT NULL)::boolean AS done
FROM todos.tasks AS t
WHERE t.id = sqlc.arg('id')::uuid AND t.owner_user_id = sqlc.arg('owner')::text;

-- name: TaskLabels :many
SELECT
task_id::text AS task_id,
label_id::text AS label_id
FROM todos.task_labels
WHERE task_id = ANY(sqlc.arg('task_ids')::uuid[])
ORDER BY label_id;

-- name: TaskSubtasks :many
SELECT
task_id::text AS task_id,
id::text AS id,
title,
done
FROM todos.subtasks
WHERE task_id = ANY(sqlc.arg('task_ids')::uuid[])
ORDER BY created_at, id;

-- name: OwnsProject :one
SELECT EXISTS(
	SELECT 1 FROM todos.projects
	WHERE id = sqlc.arg('id')::uuid AND owner_user_id = sqlc.arg('owner')::text
);

-- name: CountOwnedLabels :one
SELECT COUNT(*) FROM todos.labels
WHERE id = ANY(sqlc.arg('label_ids')::uuid[])
	AND owner_user_id = sqlc.arg('owner')::text;

-- name: DeleteRemovedTaskLabels :exec
DELETE FROM todos.task_labels
WHERE task_id = sqlc.arg('task_id')::uuid
	AND NOT (label_id = ANY(sqlc.arg('label_ids')::uuid[]));

-- name: InsertTaskLabels :exec
INSERT INTO todos.task_labels (task_id, label_id)
SELECT
sqlc.arg('task_id')::uuid AS task_id,
UNNEST(sqlc.arg('label_ids')::uuid[]) AS label_id
ON CONFLICT DO NOTHING;

-- name: CreateTask :one
INSERT INTO todos.tasks AS t (
	id, owner_user_id, project_id, section_id, title, description, due_date,
	priority, deadline, recur_rule, webhook_id, external_id
)
VALUES (
	COALESCE(sqlc.narg('new_id')::uuid, GEN_RANDOM_UUID()),
	sqlc.arg('owner')::text,
	sqlc.narg('project_id')::uuid,
	sqlc.narg('section_id')::uuid,
	sqlc.arg('title')::text,
	sqlc.arg('description')::text,
	sqlc.arg('due_date')::date,
	sqlc.arg('priority')::int,
	sqlc.arg('deadline')::date,
	sqlc.arg('recur_rule')::text,
	sqlc.narg('webhook_id')::uuid,
	sqlc.arg('external_id')::text
)
ON CONFLICT (id) DO UPDATE SET id = excluded.id
	WHERE t.owner_user_id = excluded.owner_user_id
RETURNING id;

-- name: UpdateTask :execrows
UPDATE todos.tasks
SET project_id = sqlc.narg('project_id')::uuid,
	section_id = sqlc.narg('section_id')::uuid,
	title = sqlc.arg('title')::text,
	description = sqlc.arg('description')::text,
	due_date = sqlc.arg('due_date')::date,
	priority = sqlc.arg('priority')::int,
	deadline = sqlc.arg('deadline')::date,
	recur_rule = sqlc.arg('recur_rule')::text,
	updated_at = NOW()
WHERE id = sqlc.arg('id')::uuid AND owner_user_id = sqlc.arg('owner')::text;

-- name: SetTaskDone :execrows
UPDATE todos.tasks
SET completed_at = CASE
		WHEN NOT sqlc.arg('done')::boolean THEN NULL
		ELSE COALESCE(completed_at, sqlc.arg('now')::timestamptz)
	END,
	updated_at = NOW()
WHERE id = sqlc.arg('id')::uuid AND owner_user_id = sqlc.arg('owner')::text;

-- name: DeleteTask :execrows
DELETE FROM todos.tasks
WHERE id = sqlc.arg('id')::uuid AND owner_user_id = sqlc.arg('owner')::text;

-- name: CreateSubtask :one
INSERT INTO todos.subtasks AS s (id, task_id, title)
SELECT
COALESCE(sqlc.narg('new_id')::uuid, GEN_RANDOM_UUID()) AS id,
t.id AS task_id,
	sqlc.arg('title')::text AS title
FROM todos.tasks AS t
WHERE t.id = sqlc.arg('task_id')::uuid
	AND t.owner_user_id = sqlc.arg('owner')::text
ON CONFLICT (id) DO UPDATE SET id = excluded.id
	WHERE s.task_id = excluded.task_id
RETURNING id::text, title, done;

-- name: UpdateSubtask :one
UPDATE todos.subtasks s
SET title = sqlc.arg('title')::text, done = sqlc.arg('done')::boolean
FROM todos.tasks AS t
WHERE s.id = sqlc.arg('id')::uuid
	AND t.id = s.task_id
	AND t.owner_user_id = sqlc.arg('owner')::text
RETURNING s.id::text, s.title, s.done;

-- name: DeleteSubtask :execrows
DELETE FROM todos.subtasks s
USING todos.tasks t
WHERE s.id = sqlc.arg('id')::uuid
	AND t.id = s.task_id
	AND t.owner_user_id = sqlc.arg('owner')::text;

-- name: FindWebhookTask :many
SELECT
	t.id::text,
t.number,
t.title,
	t.description,
	t.due_date::date AS due_date,
t.priority,
	t.deadline::date AS deadline,
t.recur_rule,
	COALESCE(t.project_id::text, '')::text AS project_id,
	COALESCE(t.section_id::text, '')::text AS section_id,
(t.completed_at IS NOT NULL)::boolean AS done
FROM todos.tasks AS t
WHERE t.owner_user_id = sqlc.arg('owner')::text
	AND t.webhook_id = sqlc.arg('webhook_id')::uuid
	AND t.external_id = sqlc.arg('external_id')::text;
