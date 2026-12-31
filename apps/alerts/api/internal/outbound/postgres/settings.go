package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	"tools.xdoubleu.com/apps/alerts/api/internal/outbound/postgres/sqlc"
)

// SlackSettings returns the stored Slack webhook, sealed, and whether one is set.
func (r *Repository) SlackSettings(ctx context.Context) (domain.Settings, error) {
	sealed, err := sqlc.New(r.db).SlackSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Settings{SlackWebhookSealed: nil, SlackConfigured: false}, nil
	}
	if err != nil {
		return domain.Settings{}, err
	}
	return domain.Settings{
		SlackWebhookSealed: sealed, SlackConfigured: len(sealed) > 0,
	}, nil
}

// SetSlackWebhook stores the sealed webhook, or clears it when sealed is nil.
func (r *Repository) SetSlackWebhook(ctx context.Context, sealed []byte) error {
	return sqlc.New(r.db).SetSlackWebhook(ctx, sealed)
}

// Seal encrypts plaintext with the app's sealer.
func (r *Repository) Seal(plaintext string) ([]byte, error) {
	if plaintext == "" {
		return nil, nil
	}
	return r.sealer.Encrypt([]byte(plaintext))
}

// Open decrypts ciphertext with the app's sealer.
func (r *Repository) Open(ciphertext []byte) (string, error) {
	plain, err := r.sealer.Decrypt(ciphertext)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
