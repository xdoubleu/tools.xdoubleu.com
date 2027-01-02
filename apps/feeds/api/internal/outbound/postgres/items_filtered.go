package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/apps/feeds/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/pagination"
)

// ListFilteredByUser returns a page of the user's filtered items with their
// rule, most recently filtered first, optionally for one feed.
func (repo *ItemsRepository) ListFilteredByUser(
	ctx context.Context,
	userID string,
	limit, offset int32,
	feedID *uuid.UUID,
) ([]domain.Item, bool, error) {
	safeLimit, sqlLimit := pagination.Clamp(limit)
	rows, err := sqlc.New(repo.db).ListFilteredByUser(
		ctx, sqlc.ListFilteredByUserParams{
			UserID: userID,
			Limit:  int32(sqlLimit), //nolint:gosec // pagination clamps the limit
			Offset: offset,
			FeedID: feedID,
		},
	)
	if err != nil {
		return nil, false, postgres.PgxErrorToHTTPError(err)
	}

	var out []domain.Item
	for _, row := range rows {
		item := itemFromList(
			row.ID, row.FeedID, row.Guid, row.Title, row.SourceUrl,
			row.HasContent, row.PublishedAt, row.ReadAt, row.Bookmarked,
			row.ReadProgressPct, row.IngestError, row.CreatedAt,
			row.Categories, row.FilteredAt, row.FilteredRuleID, row.RestoredAt,
			row.ExpiredAt, row.ExpiresAt,
		)
		if row.RuleID != nil {
			//nolint:exhaustruct // UserID/FilteredCount aren't needed here
			item.FilterRule = &domain.FilterRule{
				ID:        *row.RuleID,
				FeedID:    row.RuleFeedID,
				Kind:      *row.RuleKind,
				Value:     *row.RuleValue,
				CreatedAt: *row.RuleCreatedAt,
			}
		}
		out = append(out, item)
	}
	page, hasMore := pagination.Split(out, safeLimit)
	return page, hasMore, nil
}

// Restore returns one of the user's filtered items to the inbox as unread,
// marking it restored; a non-empty contentHTML replaces its body. Returns
// database.ErrResourceNotFound when no owned filtered item matches.
func (repo *ItemsRepository) Restore(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
	contentHTML string,
) (*domain.Item, error) {
	row, err := sqlc.New(repo.db).Restore(ctx, sqlc.RestoreParams{
		UserID:  userID,
		ID:      itemID,
		Column3: contentHTML,
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	item := itemFromList(
		row.ID, row.FeedID, row.Guid, row.Title, row.SourceUrl, row.HasContent,
		row.PublishedAt, row.ReadAt, row.Bookmarked, row.ReadProgressPct,
		row.IngestError, row.CreatedAt, row.Categories, row.FilteredAt,
		row.FilteredRuleID, row.RestoredAt, row.ExpiredAt, row.ExpiresAt,
	)
	return &item, nil
}
