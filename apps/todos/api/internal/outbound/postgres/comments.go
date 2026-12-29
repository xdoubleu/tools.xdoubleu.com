package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

func (r *Repository) ListComments(
	ctx context.Context,
	userID string,
	taskID uuid.UUID,
) ([]domain.Comment, error) {
	var owned bool
	if err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM todos.tasks WHERE id = $1 AND owner_user_id = $2
		)`,
		taskID, userID,
	).Scan(&owned); err != nil {
		return nil, err
	}
	if !owned {
		return nil, database.ErrResourceNotFound
	}

	rows, err := r.db.Query(ctx, `
		SELECT id::text, task_id::text, author, body, created_at
		FROM todos.comments
		WHERE task_id = $1
		ORDER BY created_at, id`,
		taskID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.Comment
	for rows.Next() {
		var c domain.Comment
		if err = rows.Scan(&c.ID, &c.TaskID, &c.Author, &c.Body, &c.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

func (r *Repository) AddComment(
	ctx context.Context,
	userID string,
	taskID uuid.UUID,
	author, body string,
) (domain.Comment, error) {
	var c domain.Comment
	err := r.db.QueryRow(ctx, `
		INSERT INTO todos.comments (owner_user_id, task_id, author, body)
		SELECT $1, t.id, $3, $4
		FROM todos.tasks t
		WHERE t.id = $2 AND t.owner_user_id = $1
		RETURNING id::text, task_id::text, author, body, created_at`,
		userID, taskID, author, body,
	).Scan(&c.ID, &c.TaskID, &c.Author, &c.Body, &c.CreatedAt)
	if err != nil {
		return domain.Comment{}, postgres.PgxErrorToHTTPError(err)
	}
	return c, nil
}
