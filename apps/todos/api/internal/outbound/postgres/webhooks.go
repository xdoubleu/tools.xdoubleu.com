package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/apps/todos/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

func webhookFromValues(
	id, ownerUserID, projectID, name string,
	createdAt time.Time,
) domain.Webhook {
	return domain.Webhook{
		ID: id, OwnerUserID: ownerUserID, ProjectID: projectID,
		Name: name, CreatedAt: createdAt,
	}
}

func (r *Repository) ListWebhooks(
	ctx context.Context,
	userID string,
	projectID uuid.NullUUID,
) ([]domain.Webhook, error) {
	rows, err := sqlc.New(r.db).ListWebhooks(ctx, sqlc.ListWebhooksParams{
		Owner: userID, ProjectID: optionalID(projectID),
	})
	if err != nil {
		return nil, err
	}
	var result []domain.Webhook
	for _, row := range rows {
		result = append(result, webhookFromValues(
			row.ID, row.OwnerUserID, row.ProjectID, row.Name,
			row.CreatedAt.Time,
		))
	}
	return result, nil
}

// CreateWebhook inserts a hook in a project the caller owns.
func (r *Repository) CreateWebhook(
	ctx context.Context,
	userID string,
	projectID uuid.UUID,
	name string,
) (domain.Webhook, error) {
	row, err := sqlc.New(r.db).CreateWebhook(ctx, sqlc.CreateWebhookParams{
		Owner: userID, Name: name, ProjectID: projectID,
	})
	if err != nil {
		return domain.Webhook{}, postgres.PgxErrorToHTTPError(err)
	}
	return webhookFromValues(
		row.ID, row.OwnerUserID, row.ProjectID, row.Name,
		row.CreatedAt.Time,
	), nil
}

func (r *Repository) UpdateWebhook(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name string,
) (domain.Webhook, error) {
	row, err := sqlc.New(r.db).UpdateWebhook(ctx, sqlc.UpdateWebhookParams{
		Name: name, ID: id, Owner: userID,
	})
	if err != nil {
		return domain.Webhook{}, postgres.PgxErrorToHTTPError(err)
	}
	return webhookFromValues(
		row.ID, row.OwnerUserID, row.ProjectID, row.Name,
		row.CreatedAt.Time,
	), nil
}

func (r *Repository) DeleteWebhook(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	done, err := sqlc.New(r.db).DeleteWebhook(ctx, sqlc.DeleteWebhookParams{
		ID: id, Owner: userID,
	})
	if err != nil {
		return err
	}
	if done == 0 {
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
	row, err := sqlc.New(r.db).GetWebhook(ctx, sqlc.GetWebhookParams{
		ID: id, Owner: userID,
	})
	if err != nil {
		return domain.Webhook{}, postgres.PgxErrorToHTTPError(err)
	}
	return webhookFromValues(
		row.ID, row.OwnerUserID, row.ProjectID, row.Name,
		row.CreatedAt.Time,
	), nil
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
