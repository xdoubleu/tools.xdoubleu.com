package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

type IntegrationsRepository struct {
	db postgres.DB
}

func (r *IntegrationsRepository) Get(
	ctx context.Context,
	userID string,
) (domain.UserIntegrations, error) {
	row, err := sqlc.New(r.db).GetIntegration(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.UserIntegrations{ //nolint:exhaustruct //other fields default to ""
			UserID: userID,
		}, nil
	}
	if err != nil {
		return domain.UserIntegrations{}, err
	}
	return domain.UserIntegrations{
		UserID:      row.UserID,
		SteamUserID: row.SteamUserID,
	}, nil
}

func (r *IntegrationsRepository) Upsert(
	ctx context.Context,
	i domain.UserIntegrations,
) error {
	return sqlc.New(r.db).UpsertIntegration(
		ctx, sqlc.UpsertIntegrationParams{
			UserID: i.UserID,
			SteamUserID: pgtype.Text{
				String: i.SteamUserID,
				Valid:  true,
			},
		},
	)
}

// SteamPlayers returns the users with a Steam account.
func (r *IntegrationsRepository) SteamPlayers(ctx context.Context) ([]string, error) {
	return sqlc.New(r.db).SteamPlayers(ctx)
}
