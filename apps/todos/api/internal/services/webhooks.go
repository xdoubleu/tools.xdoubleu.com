package services

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
)

func (s *TodosService) ListWebhooks(
	ctx context.Context,
	userID string,
	projectID uuid.NullUUID,
) ([]domain.Webhook, error) {
	return s.repo.ListWebhooks(ctx, userID, projectID)
}

func (s *TodosService) UpdateWebhook(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name string,
) (domain.Webhook, error) {
	name, err := validText("name", name, maxNameRunes)
	if err != nil {
		return domain.Webhook{}, err
	}
	return s.repo.UpdateWebhook(ctx, userID, id, name)
}

func (s *TodosService) DeleteWebhook(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.repo.DeleteWebhook(ctx, userID, id)
}
