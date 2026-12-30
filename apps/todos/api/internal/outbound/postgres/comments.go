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
	caller domain.Caller,
	taskID uuid.UUID,
) ([]domain.Comment, error) {
	var owned bool
	if err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM todos.tasks AS t
			LEFT JOIN todos.projects AS p ON p.id = t.project_id
			WHERE t.id = $1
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
		taskID, caller.UserID, caller.Admin, caller.Groups,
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
	caller domain.Caller,
	taskID uuid.UUID,
	author, body string,
) (domain.Comment, error) {
	var c domain.Comment
	err := r.db.QueryRow(ctx, `
		INSERT INTO todos.comments (owner_user_id, task_id, author, body)
		SELECT $1, t.id, $3, $4
		FROM todos.tasks AS t
		LEFT JOIN todos.projects AS p ON p.id = t.project_id
		WHERE t.id = $2
			AND (
				t.owner_user_id = $1
				OR (
					p.id IS NOT NULL
					AND (
						p.owner_user_id = $1
						OR $5::boolean
						OR EXISTS (
							SELECT 1 FROM todos.project_shares AS ps
							WHERE ps.project_id = p.id
								AND ps.group_name = ANY($6::text[])
						)
					)
				)
			)
		RETURNING id::text, task_id::text, author, body, created_at`,
		caller.UserID, taskID, author, body, caller.Admin, caller.Groups,
	).Scan(&c.ID, &c.TaskID, &c.Author, &c.Body, &c.CreatedAt)
	if err != nil {
		return domain.Comment{}, postgres.PgxErrorToHTTPError(err)
	}
	return c, nil
}
