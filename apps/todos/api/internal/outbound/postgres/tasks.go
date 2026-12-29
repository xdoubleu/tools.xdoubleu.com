package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

// viewName is the key the task list query switches on.
func viewName(v domain.View) string {
	switch v {
	case domain.ViewInbox:
		return "inbox"
	case domain.ViewToday:
		return "today"
	case domain.ViewUpcoming:
		return "upcoming"
	case domain.ViewDone:
		return "done"
	case domain.ViewOpen:
		return "open"
	}
	return "open"
}

const taskColumns = `
	t.id::text, t.number, COALESCE(t.project_id::text, ''),
	COALESCE(t.section_id::text, ''), t.title, t.description,
	t.due_date, t.priority, t.completed_at IS NOT NULL, t.deadline, t.recur_rule`

func scanTasks(rows pgx.Rows) ([]domain.Task, error) {
	var tasks []domain.Task
	for rows.Next() {
		var t domain.Task
		if err := rows.Scan(
			&t.ID, &t.Number, &t.ProjectID, &t.SectionID, &t.Title, &t.Description,
			&t.DueDate, &t.Priority, &t.Done, &t.Deadline, &t.RecurRule,
		); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

func (r *Repository) ListTasks(
	ctx context.Context,
	userID string,
	f domain.TaskFilter,
) ([]domain.Task, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+taskColumns+`
		FROM todos.tasks t
		WHERE t.owner_user_id = $1
			AND ($2::uuid IS NULL OR t.project_id = $2)
			AND ($3::uuid IS NULL OR EXISTS (
				SELECT 1 FROM todos.task_labels tl
				WHERE tl.task_id = t.id AND tl.label_id = $3
			))
			AND CASE $4::text
				WHEN 'inbox' THEN t.completed_at IS NULL AND t.project_id IS NULL
				WHEN 'today' THEN t.completed_at IS NULL AND t.due_date <= $5::date
				WHEN 'upcoming' THEN t.completed_at IS NULL AND t.due_date > $5::date
				WHEN 'done' THEN t.completed_at IS NOT NULL
				ELSE t.completed_at IS NULL
			END
		ORDER BY t.completed_at DESC NULLS LAST, t.priority DESC,
			t.due_date NULLS LAST, t.created_at, t.id`,
		userID, f.ProjectID, f.LabelID, viewName(f.View), f.Today,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks, err := scanTasks(rows)
	if err != nil {
		return nil, err
	}
	return tasks, r.attach(ctx, r.db, tasks)
}

func (r *Repository) GetTask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) (domain.Task, error) {
	return getTask(ctx, r, r.db, userID, id)
}

func getTask(
	ctx context.Context,
	r *Repository,
	q querier,
	userID string,
	id uuid.UUID,
) (domain.Task, error) {
	rows, err := q.Query(ctx, `
		SELECT `+taskColumns+`
		FROM todos.tasks t
		WHERE t.id = $1 AND t.owner_user_id = $2`,
		id, userID,
	)
	if err != nil {
		return domain.Task{}, err
	}
	defer rows.Close()
	tasks, err := scanTasks(rows)
	if err != nil {
		return domain.Task{}, err
	}
	if len(tasks) == 0 {
		return domain.Task{}, database.ErrResourceNotFound
	}
	if err = r.attach(ctx, q, tasks); err != nil {
		return domain.Task{}, err
	}
	return tasks[0], nil
}

// attach fills in the labels and subtasks of tasks.
func (r *Repository) attach(
	ctx context.Context,
	q querier,
	tasks []domain.Task,
) error {
	if len(tasks) == 0 {
		return nil
	}
	byID := make(map[string]*domain.Task, len(tasks))
	ids := make([]string, len(tasks))
	for i := range tasks {
		tasks[i].LabelIDs = []string{}
		tasks[i].Subtasks = []domain.Subtask{}
		byID[tasks[i].ID] = &tasks[i]
		ids[i] = tasks[i].ID
	}

	labelRows, err := q.Query(ctx, `
		SELECT task_id::text, label_id::text
		FROM todos.task_labels
		WHERE task_id = ANY($1::uuid[])
		ORDER BY label_id`,
		ids,
	)
	if err != nil {
		return err
	}
	defer labelRows.Close()
	for labelRows.Next() {
		var taskID, labelID string
		if err = labelRows.Scan(&taskID, &labelID); err != nil {
			return err
		}
		byID[taskID].LabelIDs = append(byID[taskID].LabelIDs, labelID)
	}
	if err = labelRows.Err(); err != nil {
		return err
	}

	subRows, err := q.Query(ctx, `
		SELECT task_id::text, id::text, title, done
		FROM todos.subtasks
		WHERE task_id = ANY($1::uuid[])
		ORDER BY created_at, id`,
		ids,
	)
	if err != nil {
		return err
	}
	defer subRows.Close()
	for subRows.Next() {
		var taskID string
		var s domain.Subtask
		if err = subRows.Scan(&taskID, &s.ID, &s.Title, &s.Done); err != nil {
			return err
		}
		byID[taskID].Subtasks = append(byID[taskID].Subtasks, s)
	}
	return subRows.Err()
}

// checkOwned fails with ErrResourceNotFound unless userID owns the project
// and every label.
func checkOwned(
	ctx context.Context,
	q querier,
	userID string,
	in domain.TaskInput,
) error {
	if in.ProjectID.Valid {
		var ok bool
		if err := q.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM todos.projects WHERE id = $1 AND owner_user_id = $2
			)`, in.ProjectID.UUID, userID,
		).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return database.ErrResourceNotFound
		}
	}
	if len(in.LabelIDs) == 0 {
		return nil
	}
	var n int
	if err := q.QueryRow(ctx, `
		SELECT count(*) FROM todos.labels
		WHERE id = ANY($1::uuid[]) AND owner_user_id = $2`,
		in.LabelIDs, userID,
	).Scan(&n); err != nil {
		return err
	}
	if n != len(in.LabelIDs) {
		return database.ErrResourceNotFound
	}
	return nil
}

func setLabels(
	ctx context.Context,
	q querier,
	taskID uuid.UUID,
	labelIDs []uuid.UUID,
) error {
	if labelIDs == nil {
		labelIDs = []uuid.UUID{}
	}
	if _, err := q.Exec(ctx, `
		DELETE FROM todos.task_labels
		WHERE task_id = $1 AND NOT (label_id = ANY($2::uuid[]))`,
		taskID, labelIDs,
	); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `
		INSERT INTO todos.task_labels (task_id, label_id)
		SELECT $1, unnest($2::uuid[])
		ON CONFLICT DO NOTHING`,
		taskID, labelIDs,
	)
	return err
}

// CreateTask inserts a task; a valid id makes repeats idempotent.
func (r *Repository) CreateTask(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	in domain.TaskInput,
) (domain.Task, error) {
	return r.inTx(ctx, func(q querier) (domain.Task, error) {
		if err := checkOwned(ctx, q, userID, in); err != nil {
			return domain.Task{}, err
		}
		var taskID uuid.UUID
		err := q.QueryRow(ctx, `
			INSERT INTO todos.tasks AS t (
				id, owner_user_id, project_id, section_id, title, description, due_date,
				priority, deadline, recur_rule, webhook_id, external_id
			)
			VALUES (
				COALESCE($1::uuid, gen_random_uuid()), $2, $3, $4, $5, $6, $7, $8, $9,
				$10, $11, $12
			)
			ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
				WHERE t.owner_user_id = EXCLUDED.owner_user_id
			RETURNING id`,
			id, userID, in.ProjectID, in.SectionID, in.Title, in.Description, in.DueDate,
			in.Priority, in.Deadline, in.RecurRule, in.WebhookID, in.ExternalID,
		).Scan(&taskID)
		if err != nil {
			return domain.Task{}, err
		}
		if err = setLabels(ctx, q, taskID, in.LabelIDs); err != nil {
			return domain.Task{}, err
		}
		return getTask(ctx, r, q, userID, taskID)
	})
}

func (r *Repository) UpdateTask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	in domain.TaskInput,
) (domain.Task, error) {
	return r.inTx(ctx, func(q querier) (domain.Task, error) {
		if err := checkOwned(ctx, q, userID, in); err != nil {
			return domain.Task{}, err
		}
		result, err := q.Exec(ctx, `
			UPDATE todos.tasks
			SET project_id = $3, section_id = $4, title = $5, description = $6,
				due_date = $7, priority = $8, deadline = $9, recur_rule = $10,
				updated_at = now()
			WHERE id = $1 AND owner_user_id = $2`,
			id, userID, in.ProjectID, in.SectionID, in.Title, in.Description, in.DueDate,
			in.Priority, in.Deadline, in.RecurRule,
		)
		if err != nil {
			return domain.Task{}, err
		}
		if result.RowsAffected() == 0 {
			return domain.Task{}, database.ErrResourceNotFound
		}
		if err = setLabels(ctx, q, id, in.LabelIDs); err != nil {
			return domain.Task{}, err
		}
		return getTask(ctx, r, q, userID, id)
	})
}

func (r *Repository) SetTaskDone(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	done bool,
	now time.Time,
) (domain.Task, error) {
	result, err := r.db.Exec(ctx, `
		UPDATE todos.tasks
		SET completed_at = CASE
				WHEN NOT $3 THEN NULL
				ELSE COALESCE(completed_at, $4)
			END,
			updated_at = now()
		WHERE id = $1 AND owner_user_id = $2`,
		id, userID, done, now,
	)
	if err != nil {
		return domain.Task{}, err
	}
	if result.RowsAffected() == 0 {
		return domain.Task{}, database.ErrResourceNotFound
	}
	return r.GetTask(ctx, userID, id)
}

func (r *Repository) DeleteTask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	result, err := r.db.Exec(ctx, `
		DELETE FROM todos.tasks WHERE id = $1 AND owner_user_id = $2`,
		id, userID,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

func (r *Repository) inTx(
	ctx context.Context,
	fn func(q querier) (domain.Task, error),
) (domain.Task, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.Task{}, err
	}
	//nolint:errcheck //a no-op after Commit
	defer tx.Rollback(ctx)

	task, err := fn(tx)
	if err != nil {
		return domain.Task{}, postgres.PgxErrorToHTTPError(err)
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.Task{}, err
	}
	return task, nil
}

func (r *Repository) CreateSubtask(
	ctx context.Context,
	userID string,
	taskID uuid.UUID,
	id uuid.NullUUID,
	title string,
) (domain.Subtask, error) {
	var s domain.Subtask
	err := r.db.QueryRow(ctx, `
		INSERT INTO todos.subtasks AS s (id, task_id, title)
		SELECT COALESCE($1::uuid, gen_random_uuid()), t.id, $4
		FROM todos.tasks t
		WHERE t.id = $2 AND t.owner_user_id = $3
		ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
			WHERE s.task_id = EXCLUDED.task_id
		RETURNING id::text, title, done`,
		id, taskID, userID, title,
	).Scan(&s.ID, &s.Title, &s.Done)
	if err != nil {
		return domain.Subtask{}, postgres.PgxErrorToHTTPError(err)
	}
	return s, nil
}

func (r *Repository) UpdateSubtask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	title string,
	done bool,
) (domain.Subtask, error) {
	var s domain.Subtask
	err := r.db.QueryRow(ctx, `
		UPDATE todos.subtasks s
		SET title = $3, done = $4
		FROM todos.tasks t
		WHERE s.id = $1 AND t.id = s.task_id AND t.owner_user_id = $2
		RETURNING s.id::text, s.title, s.done`,
		id, userID, title, done,
	).Scan(&s.ID, &s.Title, &s.Done)
	if err != nil {
		return domain.Subtask{}, postgres.PgxErrorToHTTPError(err)
	}
	return s, nil
}

func (r *Repository) DeleteSubtask(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	result, err := r.db.Exec(ctx, `
		DELETE FROM todos.subtasks s
		USING todos.tasks t
		WHERE s.id = $1 AND t.id = s.task_id AND t.owner_user_id = $2`,
		id, userID,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}
