package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/apps/feeds/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/pagination"
)

// ExpireDue hides every expirable item that arrived more than its feed's
// lifetime ago and returns how many it hid.
func (repo *ItemsRepository) ExpireDue(ctx context.Context) (int64, error) {
	done, err := sqlc.New(repo.db).ExpireDue(ctx)
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}
	return done, nil
}

// ListExpiredByUser returns a page of the user's expired items, most
// recently expired first, optionally for one feed.
func (repo *ItemsRepository) ListExpiredByUser(
	ctx context.Context,
	userID string,
	limit, offset int32,
	feedID *uuid.UUID,
) ([]domain.Item, bool, error) {
	safeLimit, sqlLimit := pagination.Clamp(limit)
	rows, err := sqlc.New(repo.db).ListExpiredByUser(
		ctx, sqlc.ListExpiredByUserParams{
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
		out = append(out, itemFromList(
			row.ID, row.FeedID, row.Guid, row.Title, row.SourceUrl,
			row.HasContent, row.PublishedAt, row.ReadAt, row.Bookmarked,
			row.ReadProgressPct, row.IngestError, row.CreatedAt,
			row.Categories, row.FilteredAt, row.FilteredRuleID, row.RestoredAt,
			row.ExpiredAt, row.ExpiresAt,
		))
	}
	page, hasMore := pagination.Split(out, safeLimit)
	return page, hasMore, nil
}

// RestoreExpired returns one of the user's expired items to the inbox as
// unread; it never expires again. Returns database.ErrResourceNotFound when
// no owned expired item matches.
func (repo *ItemsRepository) RestoreExpired(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
) (*domain.Item, error) {
	row, err := sqlc.New(repo.db).RestoreExpired(
		ctx, sqlc.RestoreExpiredParams{UserID: userID, ID: itemID},
	)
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

// DigestNewest returns the newest unread items across all users.
func (repo *ItemsRepository) DigestNewest(
	ctx context.Context,
	limit int,
) ([]domain.DigestItem, error) {
	limit32 := int32(limit) //nolint:gosec // small caller limit
	rows, err := sqlc.New(repo.db).DigestNewest(ctx, limit32)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.DigestItem
	for _, row := range rows {
		out = append(out, domain.DigestItem{
			Title:     row.Title,
			FeedTitle: row.FeedTitle,
			URL:       row.Url,
			ExpiresAt: expiresAt(row.ExpiresAt),
		})
	}
	return out, nil
}

// DigestLastChance returns the unread items across all users that expire
// within window, soonest first.
func (repo *ItemsRepository) DigestLastChance(
	ctx context.Context,
	limit int,
	window time.Duration,
) ([]domain.DigestItem, error) {
	rows, err := sqlc.New(repo.db).DigestLastChance(
		ctx, sqlc.DigestLastChanceParams{
			Limit: int32(limit), //nolint:gosec // small caller limit
			Secs:  window.Seconds(),
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.DigestItem
	for _, row := range rows {
		out = append(out, domain.DigestItem{
			Title:     row.Title,
			FeedTitle: row.FeedTitle,
			URL:       row.Url,
			ExpiresAt: expiresAt(row.ExpiresAt),
		})
	}
	return out, nil
}
