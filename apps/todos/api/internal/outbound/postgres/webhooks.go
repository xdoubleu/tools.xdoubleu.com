package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/apps/todos/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

func (r *Repository) ListWebhooks(
	ctx context.Context,
	userID string,
	projectID uuid.NullUUID,
) ([]domain.Webhook, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, owner_user_id, project_id::text, name, created_at
		FROM todos.webhooks
		WHERE owner_user_id = $1
			AND ($2::uuid IS NULL OR project_id = $2)
		ORDER BY created_at, id`,
		userID, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.Webhook
	for rows.Next() {
		var w domain.Webhook
		if err = rows.Scan(
			&w.ID, &w.OwnerUserID, &w.ProjectID, &w.Name, &w.CreatedAt,
		); err != nil {
			return nil, err
		}
		result = append(result, w)
	}
	return result, rows.Err()
}

// CreateWebhook inserts a hook in a project the caller owns.
func (r *Repository) CreateWebhook(
	ctx context.Context,
	userID string,
	projectID uuid.UUID,
	name string,
) (domain.Webhook, error) {
	var w domain.Webhook
	err := r.db.QueryRow(ctx, `
		INSERT INTO todos.webhooks (
			id, owner_user_id, project_id, name
		)
		SELECT gen_random_uuid(), $1, p.id, $3
		FROM todos.projects p
		WHERE p.id = $2 AND p.owner_user_id = $1
		RETURNING id::text, owner_user_id, project_id::text, name, created_at`,
		userID, projectID, name,
	).Scan(&w.ID, &w.OwnerUserID, &w.ProjectID, &w.Name, &w.CreatedAt)
	if err != nil {
		return domain.Webhook{}, postgres.PgxErrorToHTTPError(err)
	}
	return w, nil
}

func (r *Repository) UpdateWebhook(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name string,
) (domain.Webhook, error) {
	var w domain.Webhook
	err := r.db.QueryRow(ctx, `
		UPDATE todos.webhooks
		SET name = $3
		WHERE id = $1 AND owner_user_id = $2
		RETURNING id::text, owner_user_id, project_id::text, name, created_at`,
		id, userID, name,
	).Scan(&w.ID, &w.OwnerUserID, &w.ProjectID, &w.Name, &w.CreatedAt)
	if err != nil {
		return domain.Webhook{}, postgres.PgxErrorToHTTPError(err)
	}
	return w, nil
}

func (r *Repository) DeleteWebhook(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	result, err := r.db.Exec(ctx, `
		DELETE FROM todos.webhooks
		WHERE id = $1 AND owner_user_id = $2`,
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

// GetWebhook reads one of the caller's hooks for a delivery.
func (r *Repository) GetWebhook(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) (domain.Webhook, error) {
	var w domain.Webhook
	err := r.db.QueryRow(ctx, `
		SELECT id::text, owner_user_id, project_id::text, name, created_at
		FROM todos.webhooks
		WHERE id = $1 AND owner_user_id = $2`,
		id, userID,
	).Scan(&w.ID, &w.OwnerUserID, &w.ProjectID, &w.Name, &w.CreatedAt)
	if err != nil {
		return domain.Webhook{}, postgres.PgxErrorToHTTPError(err)
	}
	return w, nil
}

func (r *Repository) FindWebhookTask(
	ctx context.Context,
	userID string,
	webhookID uuid.UUID,
	externalID string,
) (domain.Task, error) {
	rows, err := sqlc.New(r.db).FindWebhookTask(ctx, sqlc.FindWebhookTaskParams{
		Owner: userID, WebhookID: webhookID, ExternalID: externalID,
	})
	if err != nil {
		return domain.Task{}, err
	}
	tasks := make([]domain.Task, 0, len(rows))
	for _, row := range rows {
		tasks = append(tasks, taskFromWebhookRow(row))
	}
	if len(tasks) == 0 {
		return domain.Task{}, database.ErrResourceNotFound
	}
	if err = r.attach(ctx, sqlc.New(r.db), tasks); err != nil {
		return domain.Task{}, err
	}
	return tasks[0], nil
}
