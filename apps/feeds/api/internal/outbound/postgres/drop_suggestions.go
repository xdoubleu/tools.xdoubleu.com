package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/apps/feeds/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// ListDropSuggestions returns the user's feeds that fail to poll at least
// c.MinFailures times in a row, or whose ingested, unfiltered items
// published since c.Since number at least c.MinItems with at least
// c.MinDismissedPct percent dismissed. Feeds whose suggestion the user
// dismissed are left out. Failing feeds first, then the most dismissed.
func (repo *FeedsRepository) ListDropSuggestions(
	ctx context.Context,
	userID string,
	c domain.DropCriteria,
) ([]domain.DropSuggestion, error) {
	rows, err := sqlc.New(repo.db).ListDropSuggestions(
		ctx, sqlc.ListDropSuggestionsParams{
			UserID:          userID,
			Since:           c.Since,
			MinFailures:     int32(c.MinFailures), //nolint:gosec // small threshold
			FailingReason:   domain.DropReasonFailing,
			DismissedReason: domain.DropReasonDismissed,
			MinItems:        int64(c.MinItems),
			MinDismissedPct: int64(c.MinDismissedPct),
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.DropSuggestion
	for _, row := range rows {
		out = append(out, domain.DropSuggestion{
			FeedID:              row.ID,
			FeedTitle:           row.Title,
			FeedURL:             row.Url,
			Reason:              row.Reason,
			ConsecutiveFailures: int(row.ConsecutiveFailures),
			LastError:           row.LastError,
			ItemCount:           int(row.ItemCount),
			DismissedCount:      int(row.DismissedCount),
		})
	}
	return out, nil
}

// DismissDropSuggestion records that the user doesn't want feedID suggested
// for dropping again; dismissing twice is a no-op. Returns
// database.ErrResourceNotFound when feedID isn't the user's.
func (repo *FeedsRepository) DismissDropSuggestion(
	ctx context.Context,
	userID string,
	feedID uuid.UUID,
) error {
	owned, err := sqlc.New(repo.db).DismissDropSuggestion(
		ctx, sqlc.DismissDropSuggestionParams{FeedID: feedID, UserID: userID},
	)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if !owned {
		return database.ErrResourceNotFound
	}
	return nil
}
