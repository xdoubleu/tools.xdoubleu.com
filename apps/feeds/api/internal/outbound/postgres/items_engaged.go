package postgres

import (
	"context"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/apps/feeds/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// ListEngaged returns the user's read, bookmarked or dismissed items with
// their feed's title, oldest first. Filtered items are the user's rules, not
// a reaction to the item, so they're left out.
func (repo *ItemsRepository) ListEngaged(
	ctx context.Context,
	userID string,
) ([]domain.EngagedItem, error) {
	rows, err := sqlc.New(repo.db).ListEngaged(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.EngagedItem
	for _, row := range rows {
		out = append(out, domain.EngagedItem{
			ID:              row.ID,
			Title:           row.Title,
			FeedTitle:       row.FeedTitle,
			Categories:      row.Categories,
			ReadAt:          row.ReadAt,
			Dismissed:       row.Dismissed,
			Bookmarked:      row.Bookmarked,
			ReadProgressPct: int(row.ReadProgressPct),
		})
	}
	return out, nil
}
