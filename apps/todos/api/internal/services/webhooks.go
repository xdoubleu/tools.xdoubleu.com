package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
)

const webhookTokenBytes = 32

// newWebhookToken returns a fresh bearer token and the hash stored for it.
func newWebhookToken() (string, string, error) {
	raw := make([]byte, webhookTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	token := hex.EncodeToString(raw)
	return token, hashWebhookToken(token), nil
}

func hashWebhookToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *TodosService) ListWebhooks(
	ctx context.Context,
	userID string,
	projectID uuid.NullUUID,
) ([]domain.Webhook, error) {
	return s.repo.ListWebhooks(ctx, userID, projectID)
}

func (s *TodosService) CreateWebhook(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	projectID uuid.UUID,
	name string,
) (domain.Webhook, string, error) {
	if projectID == uuid.Nil {
		return domain.Webhook{}, "", invalid("projectId is required")
	}
	name, err := validText("name", name, maxNameRunes)
	if err != nil {
		return domain.Webhook{}, "", err
	}
	token, tokenHash, err := newWebhookToken()
	if err != nil {
		return domain.Webhook{}, "", err
	}
	hook, err := s.repo.CreateWebhook(ctx, userID, id, projectID, name, tokenHash)
	if err != nil {
		return domain.Webhook{}, "", err
	}
	return hook, token, nil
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

func (s *TodosService) RotateWebhook(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) (domain.Webhook, string, error) {
	token, tokenHash, err := newWebhookToken()
	if err != nil {
		return domain.Webhook{}, "", err
	}
	hook, err := s.repo.RotateWebhook(ctx, userID, id, tokenHash)
	if err != nil {
		return domain.Webhook{}, "", err
	}
	return hook, token, nil
}

func (s *TodosService) DeleteWebhook(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.repo.DeleteWebhook(ctx, userID, id)
}

// authenticateWebhook finds the hook and checks its bearer token in constant
// time. Unknown hooks and wrong tokens are indistinguishable.
func (s *TodosService) authenticateWebhook(
	ctx context.Context,
	hookID uuid.UUID,
	token string,
) (domain.Webhook, error) {
	hook, storedHash, err := s.repo.GetWebhookWithSecret(ctx, hookID)
	if err != nil {
		if errors.Is(err, database.ErrResourceNotFound) {
			return domain.Webhook{}, ErrUnauthorized
		}
		return domain.Webhook{}, err
	}
	if token == "" {
		return domain.Webhook{}, ErrUnauthorized
	}
	got := hashWebhookToken(token)
	if subtle.ConstantTimeCompare([]byte(got), []byte(storedHash)) != 1 {
		return domain.Webhook{}, ErrUnauthorized
	}
	return hook, nil
}
