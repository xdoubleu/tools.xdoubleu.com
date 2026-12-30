package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/movies/api/internal/outbound/postgres/sqlc"
)

// GetProviderIDs returns the user's picked services; none until they save.
func (r *MoviesRepository) GetProviderIDs(
	ctx context.Context,
	userID string,
) ([]int64, error) {
	ids, err := sqlc.New(r.db).GetProviderIDs(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return []int64{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]int64, len(ids))
	for i, id := range ids {
		out[i] = int64(id)
	}
	return out, nil
}

// SetProviderIDs replaces the user's picked services.
func (r *MoviesRepository) SetProviderIDs(
	ctx context.Context,
	userID string,
	ids []int64,
) error {
	providerIDs := make([]int32, len(ids))
	for i, id := range ids {
		providerIDs[i] = int32(id) //nolint:gosec // TMDB provider IDs
	}
	return sqlc.New(r.db).SetProviderIDs(ctx, sqlc.SetProviderIDsParams{
		UserID: userID, ProviderIds: providerIDs,
	})
}
