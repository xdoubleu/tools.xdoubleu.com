-- name: ListForUser :many
SELECT
lp.id,
lp.user_id,
lp.title,
lp.goal,
lp.routine,
	lp.created_at,
lp.updated_at,
lp.paused,
	(SELECT COUNT(*) FROM learningpaths.modules AS m
		WHERE m.learning_path_id = lp.id)::int AS module_count,
	(SELECT COUNT(*) FROM learningpaths.items AS i
		INNER JOIN learningpaths.modules AS m ON i.module_id = m.id
		WHERE m.learning_path_id = lp.id)::int AS item_count,
	(SELECT COUNT(*) FROM learningpaths.items AS i
		INNER JOIN learningpaths.modules AS m ON i.module_id = m.id
		WHERE m.learning_path_id = lp.id AND i.completed)::int AS completed_item_count
FROM learningpaths.learning_paths AS lp
WHERE lp.user_id = $1
ORDER BY lp.title, lp.id
LIMIT $2 OFFSET $3;

-- name: GetByID :one
SELECT
id,
user_id,
title,
goal,
routine,
created_at,
updated_at,
	todoist_section_id,
reminder_schedules,
paused
FROM learningpaths.learning_paths
WHERE id = $1;

-- name: ListForSync :many
SELECT
id,
user_id,
title,
goal,
routine,
created_at,
updated_at,
	todoist_section_id,
reminder_schedules,
paused
FROM learningpaths.learning_paths
WHERE user_id = $1
ORDER BY created_at, id;

-- name: CreatePath :one
INSERT INTO learningpaths.learning_paths
	(user_id, title, goal, routine, reminder_schedules)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, created_at, updated_at;

-- name: UpdatePath :exec
UPDATE learningpaths.learning_paths
SET title = $2, goal = $3, routine = $4, reminder_schedules = $6,
	updated_at = NOW()
WHERE id = $1 AND user_id = $5;

-- name: DeletePath :exec
DELETE FROM learningpaths.learning_paths
WHERE id = $1 AND user_id = $2;

-- name: UpdateModule :exec
UPDATE learningpaths.modules
SET title = $2, sort_order = $3, quiz = $4
WHERE id = $1;

-- name: InsertModule :one
INSERT INTO learningpaths.modules (learning_path_id, title, sort_order, quiz)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: DeleteModule :exec
DELETE FROM learningpaths.modules
WHERE id = $1;

-- name: UpdateItem :exec
UPDATE learningpaths.items
SET type = $2, description = $3, sort_order = $4,
	linked_book_id = $5, due = $6
WHERE id = $1;

-- name: InsertItem :one
INSERT INTO learningpaths.items
(module_id, type, description, sort_order, completed,
linked_book_id, due)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;

-- name: DeleteItem :exec
DELETE FROM learningpaths.items
WHERE id = $1;

-- name: ListModules :many
SELECT
id,
learning_path_id,
title,
sort_order,
quiz
FROM learningpaths.modules
WHERE learning_path_id = $1
ORDER BY sort_order;

-- name: ListItemsForPath :many
SELECT
i.id,
i.module_id,
i.type,
i.description,
i.sort_order,
i.completed,
	i.linked_book_id,
i.todoist_task_id,
i.due
FROM learningpaths.items AS i
INNER JOIN learningpaths.modules AS m ON i.module_id = m.id
WHERE m.learning_path_id = $1
ORDER BY i.sort_order;

-- name: DeleteResources :exec
DELETE FROM learningpaths.resources
WHERE learning_path_id = $1;

-- name: InsertResource :one
INSERT INTO learningpaths.resources
(learning_path_id, text, sort_order, linked_book_id, linked_feed_item_id)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: ListResources :many
SELECT
id,
learning_path_id,
text,
sort_order,
	linked_book_id,
linked_feed_item_id
FROM learningpaths.resources
WHERE learning_path_id = $1
ORDER BY sort_order;

-- name: RecordItemProgress :execrows
UPDATE learningpaths.items
SET completed = $1
WHERE learningpaths.items.id = $2
AND module_id IN (
	SELECT m.id
	FROM learningpaths.modules AS m
	INNER JOIN learningpaths.learning_paths AS lp ON m.learning_path_id = lp.id
	WHERE lp.user_id = $3
);

-- name: GetItemForUser :one
SELECT
i.id,
i.module_id,
i.type,
i.description,
i.sort_order,
       i.completed,
i.linked_book_id,
i.due,
lp.title AS path_title
FROM learningpaths.items AS i
INNER JOIN learningpaths.modules AS m ON i.module_id = m.id
INNER JOIN learningpaths.learning_paths AS lp ON m.learning_path_id = lp.id
WHERE i.id = $1 AND lp.user_id = $2;

-- name: GetPathIDForItem :one
SELECT m.learning_path_id
FROM learningpaths.items AS i
INNER JOIN learningpaths.modules AS m ON i.module_id = m.id
INNER JOIN learningpaths.learning_paths AS lp ON m.learning_path_id = lp.id
WHERE i.id = $1 AND lp.user_id = $2;

-- name: SetItemTodoistTaskID :exec
UPDATE learningpaths.items SET todoist_task_id = $1
WHERE id = $2;

-- name: SetTodoistSectionID :exec
UPDATE learningpaths.learning_paths
SET todoist_section_id = NULLIF($1, '')
WHERE id = $2;

-- name: GetUserTodoistProjectID :one
SELECT project_id FROM learningpaths.todoist_projects
WHERE user_id = $1;

-- name: SetUserTodoistProjectID :exec
INSERT INTO learningpaths.todoist_projects (user_id, project_id)
VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE SET project_id = excluded.project_id;

-- name: SetPaused :exec
UPDATE learningpaths.learning_paths
SET paused = $3, updated_at = NOW()
WHERE id = $1 AND user_id = $2;
