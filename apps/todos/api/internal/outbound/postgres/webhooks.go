package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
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

// CreateWebhook inserts a hook in a project the caller owns; a valid id makes
// repeats idempotent.
func (r *Repository) CreateWebhook(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	projectID uuid.UUID,
	name, tokenHash string,
) (domain.Webhook, error) {
	var w domain.Webhook
	err := r.db.QueryRow(ctx, `
		INSERT INTO todos.webhooks AS w (
			id, owner_user_id, project_id, name, token_hash
		)
		SELECT COALESCE($1::uuid, gen_random_uuid()), $2, p.id, $4, $5
		FROM todos.projects p
		WHERE p.id = $3 AND p.owner_user_id = $2
		ON CONFLICT (id) DO UPDATE SET
			id = EXCLUDED.id, token_hash = EXCLUDED.token_hash
			WHERE w.owner_user_id = EXCLUDED.owner_user_id
		RETURNING id::text, owner_user_id, project_id::text, name, created_at`,
		id, userID, projectID, name, tokenHash,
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

func (r *Repository) RotateWebhook(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	tokenHash string,
) (domain.Webhook, error) {
	var w domain.Webhook
	err := r.db.QueryRow(ctx, `
		UPDATE todos.webhooks
		SET token_hash = $3
		WHERE id = $1 AND owner_user_id = $2
		RETURNING id::text, owner_user_id, project_id::text, name, created_at`,
		id, userID, tokenHash,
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

// GetWebhookWithSecret reads a hook and its token hash for authentication.
func (r *Repository) GetWebhookWithSecret(
	ctx context.Context,
	id uuid.UUID,
) (domain.Webhook, string, error) {
	var w domain.Webhook
	var tokenHash string
	err := r.db.QueryRow(ctx, `
		SELECT id::text, owner_user_id, project_id::text, name, created_at,
			token_hash
		FROM todos.webhooks
		WHERE id = $1`,
		id,
	).Scan(
		&w.ID, &w.OwnerUserID, &w.ProjectID, &w.Name, &w.CreatedAt, &tokenHash,
	)
	if err != nil {
		return domain.Webhook{}, "", postgres.PgxErrorToHTTPError(err)
	}
	return w, tokenHash, nil
}

func (r *Repository) FindWebhookTask(
	ctx context.Context,
	userID string,
	webhookID uuid.UUID,
	externalID string,
) (domain.Task, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+taskColumns+`
		FROM todos.tasks t
		WHERE t.owner_user_id = $1
			AND t.webhook_id = $2
			AND t.external_id = $3`,
		userID, webhookID, externalID,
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
	if err = r.attach(ctx, r.db, tasks); err != nil {
		return domain.Task{}, err
	}
	return tasks[0], nil
}
