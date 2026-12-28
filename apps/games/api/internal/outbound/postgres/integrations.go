package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

type IntegrationsRepository struct {
	db postgres.DB
}

func (r *IntegrationsRepository) Get(
	ctx context.Context,
	userID string,
) (domain.UserIntegrations, error) {
	var i domain.UserIntegrations
	err := r.db.QueryRow(ctx, `
		SELECT user_id, steam_user_id
		FROM games.user_integrations
		WHERE user_id = $1
	`, userID).Scan(
		&i.UserID,
		&i.SteamUserID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.UserIntegrations{ //nolint:exhaustruct //other fields default to ""
			UserID: userID,
		}, nil
	}
	return i, err
}

func (r *IntegrationsRepository) Upsert(
	ctx context.Context,
	i domain.UserIntegrations,
) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO games.user_integrations
		    (user_id, steam_user_id, updated_at)
		VALUES ($1, $2, now())
		ON CONFLICT (user_id) DO UPDATE SET
			steam_user_id = EXCLUDED.steam_user_id,
			updated_at    = now()
	`,
		i.UserID,
		i.SteamUserID,
	)
	return err
}

// SteamPlayers returns the users with a Steam account.
func (r *IntegrationsRepository) SteamPlayers(ctx context.Context) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT user_id
		FROM games.user_integrations
		WHERE steam_user_id <> ''
		ORDER BY user_id
	`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
