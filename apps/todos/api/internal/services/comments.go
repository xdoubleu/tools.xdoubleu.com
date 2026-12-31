package services

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
)

const maxCommentRunes = 10000

func (s *TodosService) ListComments(
	ctx context.Context,
	userID string,
	taskID uuid.UUID,
) ([]domain.Comment, error) {
	return s.repo.ListComments(ctx, caller(ctx, userID), taskID)
}

func (s *TodosService) AddComment(
	ctx context.Context,
	userID string,
	taskID uuid.UUID,
	author, body string,
) (domain.Comment, error) {
	body, err := validText("body", body, maxCommentRunes)
	if err != nil {
		return domain.Comment{}, err
	}
	return s.repo.AddComment(ctx, caller(ctx, userID), taskID, author, body)
}
