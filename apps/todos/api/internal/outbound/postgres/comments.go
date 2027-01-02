package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/apps/todos/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

func (r *Repository) ListComments(
	ctx context.Context,
	caller domain.Caller,
	taskID uuid.UUID,
) ([]domain.Comment, error) {
	q := sqlc.New(r.db)
	owned, err := q.CanAccessTask(ctx, sqlc.CanAccessTaskParams{
		TaskID: taskID, Owner: caller.UserID,
		Admin: caller.Admin, Groups: caller.Groups,
	})
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, database.ErrResourceNotFound
	}

	rows, err := q.ListComments(ctx, taskID)
	if err != nil {
		return nil, err
	}
	var result []domain.Comment
	for _, row := range rows {
		result = append(result, domain.Comment{
			ID: row.ID, TaskID: row.TaskID, Author: row.Author,
			Body: row.Body, CreatedAt: row.CreatedAt.Time,
		})
	}
	return result, nil
}

func (r *Repository) AddComment(
	ctx context.Context,
	caller domain.Caller,
	taskID uuid.UUID,
	author, body string,
) (domain.Comment, error) {
	row, err := sqlc.New(r.db).AddComment(ctx, sqlc.AddCommentParams{
		Owner: caller.UserID, Author: author, Body: body, TaskID: taskID,
		Admin: caller.Admin, Groups: caller.Groups,
	})
	if err != nil {
		return domain.Comment{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.Comment{
		ID: row.ID, TaskID: row.TaskID, Author: row.Author,
		Body: row.Body, CreatedAt: row.CreatedAt.Time,
	}, nil
}
