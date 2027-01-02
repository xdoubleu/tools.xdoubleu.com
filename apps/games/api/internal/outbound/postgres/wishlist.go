package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// GetWishlist returns userID's wishlist, highest Steam priority first
// (priority 0 means unranked and sorts last).
func (repo *SteamRepository) GetWishlist(
	ctx context.Context,
	userID string,
) ([]domain.WishlistItem, error) {
	rows, err := sqlc.New(repo.db).GetWishlist(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	items := make([]domain.WishlistItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, domain.WishlistItem{
			ID:              int(row.GameID),
			Name:            row.Name,
			ImageURL:        row.ImageUrl,
			SmallCapsuleURL: row.SmallCapsuleUrl,
			HeaderURL:       row.HeaderUrl,
			Priority:        int(row.Priority),
			AddedAt:         timePtr(row.AddedAt),
		})
	}

	return items, nil
}

// ReplaceWishlist makes items userID's whole wishlist, in one transaction.
func (repo *SteamRepository) ReplaceWishlist(
	ctx context.Context,
	userID string,
	items []domain.WishlistItem,
) error {
	return repo.WithTx(ctx, func(tx pgx.Tx) error {
		queries := sqlc.New(tx)
		if err := queries.DeleteWishlist(ctx, userID); err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}

		for _, it := range items {
			err := queries.InsertWishlistItem(
				ctx, sqlc.InsertWishlistItemParams{
					GameID:          int64(it.ID),
					UserID:          userID,
					Name:            it.Name,
					ImageUrl:        it.ImageURL,
					SmallCapsuleUrl: it.SmallCapsuleURL,
					HeaderUrl:       it.HeaderURL,
					Priority:        int32(it.Priority), //nolint:gosec //Steam priority
					AddedAt:         timestamptz(it.AddedAt),
				},
			)
			if err != nil {
				return postgres.PgxErrorToHTTPError(err)
			}
		}
		return nil
	})
}
