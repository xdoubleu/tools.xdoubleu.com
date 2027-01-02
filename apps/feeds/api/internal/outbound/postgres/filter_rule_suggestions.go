package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/apps/feeds/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// ListSuggestions returns, per feed and category (grouped ignoring case),
// the user's items published since c.Since that are ingested, unfiltered
// and never restored, where there are at least c.MinItems and at most
// c.MaxReadPct percent are read. Categories a category rule covers (the
// feed's or a global one) or the user dismissed are left out. Least read
// first.
func (repo *FilterRulesRepository) ListSuggestions(
	ctx context.Context,
	userID string,
	c domain.SuggestionCriteria,
) ([]domain.FilterRuleSuggestion, error) {
	rows, err := sqlc.New(repo.db).ListFilterRuleSuggestions(
		ctx, sqlc.ListFilterRuleSuggestionsParams{
			UserID:         userID,
			Since:          c.Since,
			MinItems:       int64(c.MinItems),
			MaxReadPct:     int64(c.MaxReadPct),
			MaxCategoryLen: int32(c.MaxCategoryLen), //nolint:gosec // small limit
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var out []domain.FilterRuleSuggestion
	for _, row := range rows {
		out = append(out, domain.FilterRuleSuggestion{
			FeedID:    row.FeedID,
			FeedTitle: row.Title,
			FeedURL:   row.Url,
			Category:  row.Category,
			ItemCount: int(row.ItemCount),
			ReadCount: int(row.ReadCount),
		})
	}
	return out, nil
}

// DismissSuggestion records that the user doesn't want feedID's category
// suggested again; dismissing twice is a no-op. Returns
// database.ErrResourceNotFound when feedID isn't the user's.
func (repo *FilterRulesRepository) DismissSuggestion(
	ctx context.Context,
	userID string,
	feedID uuid.UUID,
	category string,
) error {
	owned, err := sqlc.New(repo.db).DismissFilterRuleSuggestion(
		ctx, sqlc.DismissFilterRuleSuggestionParams{
			FeedID: feedID, UserID: userID, Category: category,
		},
	)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if !owned {
		return database.ErrResourceNotFound
	}
	return nil
}
