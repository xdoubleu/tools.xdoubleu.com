package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/apps/todos/api/internal/outbound/postgres/sqlc"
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

func optionalID(id uuid.NullUUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	return &id.UUID
}

func taskFromRow(row sqlc.ListTasksRow) domain.Task {
	return domain.Task{
		ID: row.TID, Number: row.Number, ProjectID: row.ProjectID,
		SectionID: row.SectionID, Title: row.Title,
		Description: row.Description, DueDate: row.DueDate,
		Priority: int(row.Priority), Done: row.Done, Deadline: row.Deadline,
		RecurRule: row.RecurRule, LabelIDs: nil, Subtasks: nil,
	}
}

func taskFromGetRow(row sqlc.GetTaskRow) domain.Task {
	return domain.Task{
		ID: row.TID, Number: row.Number, ProjectID: row.ProjectID,
		SectionID: row.SectionID, Title: row.Title,
		Description: row.Description, DueDate: row.DueDate,
		Priority: int(row.Priority), Done: row.Done, Deadline: row.Deadline,
		RecurRule: row.RecurRule, LabelIDs: nil, Subtasks: nil,
	}
}

func taskFromWebhookRow(row sqlc.FindWebhookTaskRow) domain.Task {
	return domain.Task{
		ID: row.TID, Number: row.Number, ProjectID: row.ProjectID,
		SectionID: row.SectionID, Title: row.Title,
		Description: row.Description, DueDate: row.DueDate,
		Priority: int(row.Priority), Done: row.Done, Deadline: row.Deadline,
		RecurRule: row.RecurRule, LabelIDs: nil, Subtasks: nil,
	}
}

func (r *Repository) ListTasks(
	ctx context.Context,
	caller domain.Caller,
	f domain.TaskFilter,
) ([]domain.Task, error) {
	rows, err := sqlc.New(r.db).ListTasks(ctx, sqlc.ListTasksParams{
		Owner:     caller.UserID,
		Admin:     caller.Admin,
		Groups:    caller.Groups,
		ProjectID: optionalID(f.ProjectID),
		LabelID:   optionalID(f.LabelID),
		View:      viewName(f.View),
		Today:     &f.Today,
	})
	if err != nil {
		return nil, err
	}
	var tasks []domain.Task
	for _, row := range rows {
		tasks = append(tasks, taskFromRow(row))
	}
	return tasks, r.attach(ctx, sqlc.New(r.db), tasks)
}

func (r *Repository) GetTask(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
) (domain.Task, error) {
	return getTask(ctx, r, sqlc.New(r.db), caller, id)
}

func getTask(
	ctx context.Context,
	r *Repository,
	q *sqlc.Queries,
	caller domain.Caller,
	id uuid.UUID,
) (domain.Task, error) {
	rows, err := q.GetTask(ctx, sqlc.GetTaskParams{
		ID: id, Owner: caller.UserID, Admin: caller.Admin, Groups: caller.Groups,
	})
	if err != nil {
		return domain.Task{}, err
	}
	tasks := make([]domain.Task, 0, len(rows))
	for _, row := range rows {
		tasks = append(tasks, taskFromGetRow(row))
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
	q *sqlc.Queries,
	tasks []domain.Task,
) error {
	if len(tasks) == 0 {
		return nil
	}
	byID := make(map[string]*domain.Task, len(tasks))
	ids := make([]uuid.UUID, len(tasks))
	for i := range tasks {
		tasks[i].LabelIDs = []string{}
		tasks[i].Subtasks = []domain.Subtask{}
		byID[tasks[i].ID] = &tasks[i]
		ids[i], _ = uuid.Parse(tasks[i].ID)
	}

	labelRows, err := q.TaskLabels(ctx, ids)
	if err != nil {
		return err
	}
	for _, row := range labelRows {
		byID[row.TaskID].LabelIDs = append(byID[row.TaskID].LabelIDs, row.LabelID)
	}

	subRows, err := q.TaskSubtasks(ctx, ids)
	if err != nil {
		return err
	}
	for _, row := range subRows {
		byID[row.TaskID].Subtasks = append(byID[row.TaskID].Subtasks, domain.Subtask{
			ID: row.ID, Title: row.Title, Done: row.Done,
		})
	}
	return nil
}

// checkOwned fails with ErrResourceNotFound unless caller can use the project
// and owns every label.
func checkOwned(
	ctx context.Context,
	q *sqlc.Queries,
	caller domain.Caller,
	in domain.TaskInput,
) error {
	if in.ProjectID.Valid {
		ok, err := q.OwnsProject(ctx, sqlc.OwnsProjectParams{
			ID: in.ProjectID.UUID, Owner: caller.UserID,
			Admin: caller.Admin, Groups: caller.Groups,
		})
		if err != nil {
			return err
		}
		if !ok {
			return database.ErrResourceNotFound
		}
	}
	if len(in.LabelIDs) == 0 {
		return nil
	}
	n, err := q.CountOwnedLabels(ctx, sqlc.CountOwnedLabelsParams{
		LabelIds: in.LabelIDs, Owner: caller.UserID,
	})
	if err != nil {
		return err
	}
	if n != int64(len(in.LabelIDs)) {
		return database.ErrResourceNotFound
	}
	return nil
}

func setLabels(
	ctx context.Context,
	q *sqlc.Queries,
	taskID uuid.UUID,
	labelIDs []uuid.UUID,
) error {
	if labelIDs == nil {
		labelIDs = []uuid.UUID{}
	}
	if err := q.DeleteRemovedTaskLabels(ctx, sqlc.DeleteRemovedTaskLabelsParams{
		TaskID: taskID, LabelIds: labelIDs,
	}); err != nil {
		return err
	}
	return q.InsertTaskLabels(ctx, sqlc.InsertTaskLabelsParams{
		TaskID: taskID, LabelIds: labelIDs,
	})
}

// CreateTask inserts a task; a valid id makes repeats idempotent.
func (r *Repository) CreateTask(
	ctx context.Context,
	caller domain.Caller,
	id uuid.NullUUID,
	in domain.TaskInput,
) (domain.Task, error) {
	return r.inTx(ctx, func(q *sqlc.Queries) (domain.Task, error) {
		if err := checkOwned(ctx, q, caller, in); err != nil {
			return domain.Task{}, err
		}
		taskID, err := q.CreateTask(ctx, sqlc.CreateTaskParams{
			NewID:       optionalID(id),
			Owner:       caller.UserID,
			ProjectID:   optionalID(in.ProjectID),
			SectionID:   optionalID(in.SectionID),
			Title:       in.Title,
			Description: in.Description,
			DueDate:     in.DueDate,
			Priority:    int32(in.Priority), //nolint:gosec //priority is 0..4
			Deadline:    in.Deadline,
			RecurRule:   in.RecurRule,
			WebhookID:   optionalID(in.WebhookID),
			ExternalID:  in.ExternalID,
		})
		if err != nil {
			return domain.Task{}, err
		}
		if err = setLabels(ctx, q, taskID, in.LabelIDs); err != nil {
			return domain.Task{}, err
		}
		return getTask(ctx, r, q, caller, taskID)
	})
}

func (r *Repository) UpdateTask(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
	in domain.TaskInput,
) (domain.Task, error) {
	return r.inTx(ctx, func(q *sqlc.Queries) (domain.Task, error) {
		if err := checkOwned(ctx, q, caller, in); err != nil {
			return domain.Task{}, err
		}
		done, err := q.UpdateTask(ctx, sqlc.UpdateTaskParams{
			ID:          id,
			Owner:       caller.UserID,
			Admin:       caller.Admin,
			Groups:      caller.Groups,
			ProjectID:   optionalID(in.ProjectID),
			SectionID:   optionalID(in.SectionID),
			Title:       in.Title,
			Description: in.Description,
			DueDate:     in.DueDate,
			Priority:    int32(in.Priority), //nolint:gosec //priority is 0..4
			Deadline:    in.Deadline,
			RecurRule:   in.RecurRule,
		})
		if err != nil {
			return domain.Task{}, err
		}
		if done == 0 {
			return domain.Task{}, database.ErrResourceNotFound
		}
		if err = setLabels(ctx, q, id, in.LabelIDs); err != nil {
			return domain.Task{}, err
		}
		return getTask(ctx, r, q, caller, id)
	})
}

func (r *Repository) SetTaskDone(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
	done bool,
	now time.Time,
) (domain.Task, error) {
	n, err := sqlc.New(r.db).SetTaskDone(ctx, sqlc.SetTaskDoneParams{
		ID: id, Owner: caller.UserID, Admin: caller.Admin, Groups: caller.Groups,
		Done: done,
		Now:  pgtype.Timestamptz{Time: now, Valid: true, InfinityModifier: pgtype.Finite},
	})
	if err != nil {
		return domain.Task{}, err
	}
	if n == 0 {
		return domain.Task{}, database.ErrResourceNotFound
	}
	return r.GetTask(ctx, caller, id)
}

func (r *Repository) DeleteTask(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
) error {
	n, err := sqlc.New(r.db).DeleteTask(ctx, sqlc.DeleteTaskParams{
		ID: id, Owner: caller.UserID, Admin: caller.Admin, Groups: caller.Groups,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

func (r *Repository) inTx(
	ctx context.Context,
	fn func(q *sqlc.Queries) (domain.Task, error),
) (domain.Task, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.Task{}, err
	}
	//nolint:errcheck //a no-op after Commit
	defer tx.Rollback(ctx)

	task, err := fn(sqlc.New(tx))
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
	caller domain.Caller,
	taskID uuid.UUID,
	id uuid.NullUUID,
	title string,
) (domain.Subtask, error) {
	row, err := sqlc.New(r.db).CreateSubtask(ctx, sqlc.CreateSubtaskParams{
		NewID: optionalID(id), Title: title, TaskID: taskID, Owner: caller.UserID,
		Admin: caller.Admin, Groups: caller.Groups,
	})
	if err != nil {
		return domain.Subtask{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.Subtask{ID: row.ID, Title: row.Title, Done: row.Done}, nil
}

func (r *Repository) UpdateSubtask(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
	title string,
	done bool,
) (domain.Subtask, error) {
	var s domain.Subtask
	err := r.db.QueryRow(ctx, `
		UPDATE todos.subtasks AS s
		SET title = $2, done = $3
		WHERE s.id = $1
			AND EXISTS (
				SELECT 1
				FROM todos.tasks AS t
				LEFT JOIN todos.projects AS p ON t.project_id = p.id
				WHERE t.id = s.task_id
					AND (
						t.owner_user_id = $4
						OR (
							p.id IS NOT NULL
							AND (
								p.owner_user_id = $4
								OR $5::boolean
								OR EXISTS (
									SELECT 1 FROM todos.project_shares AS ps
									WHERE ps.project_id = p.id
										AND ps.group_name = ANY($6::text[])
								)
							)
						)
					)
			)
		RETURNING s.id::text, s.title, s.done`,
		id, title, done, caller.UserID, caller.Admin, caller.Groups,
	).Scan(&s.ID, &s.Title, &s.Done)
	if err != nil {
		return domain.Subtask{}, postgres.PgxErrorToHTTPError(err)
	}
	return s, nil
}

func (r *Repository) DeleteSubtask(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
) error {
	result, err := r.db.Exec(ctx, `
		DELETE FROM todos.subtasks AS s
		WHERE s.id = $1
			AND EXISTS (
				SELECT 1
				FROM todos.tasks AS t
				LEFT JOIN todos.projects AS p ON t.project_id = p.id
				WHERE t.id = s.task_id
					AND (
						t.owner_user_id = $2
						OR (
							p.id IS NOT NULL
							AND (
								p.owner_user_id = $2
								OR $3::boolean
								OR EXISTS (
									SELECT 1 FROM todos.project_shares AS ps
									WHERE ps.project_id = p.id
										AND ps.group_name = ANY($4::text[])
								)
							)
						)
					)
			)`,
		id, caller.UserID, caller.Admin, caller.Groups,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}
