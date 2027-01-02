package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/apps/feeds/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// FeedsRepository stores feed subscriptions (feeds.feeds).
type FeedsRepository struct {
	db postgres.DB
}

func feedFromFields(
	id uuid.UUID,
	userID string,
	url *string,
	title, sourceType string,
	inboundToken, etag, lastModified *string,
	lastFetchedAt *time.Time,
	lastError *string,
	consecutiveFailures int32,
	notifiedAt *time.Time,
	expiryDays int32,
	createdAt, updatedAt time.Time,
) *domain.Feed {
	f := domain.Feed{
		ID:                  id,
		UserID:              userID,
		URL:                 "",
		Title:               title,
		SourceType:          sourceType,
		InboundToken:        inboundToken,
		ETag:                etag,
		LastModified:        lastModified,
		LastFetchedAt:       lastFetchedAt,
		LastError:           lastError,
		ConsecutiveFailures: int(consecutiveFailures),
		NotifiedAt:          notifiedAt,
		ExpiryDays:          int(expiryDays),
		CreatedAt:           createdAt,
		UpdatedAt:           updatedAt,
	}
	if url != nil {
		f.URL = *url
	}
	return &f
}

// List returns the user's feeds ordered by title, then URL.
func (repo *FeedsRepository) List(
	ctx context.Context,
	userID string,
) ([]domain.Feed, error) {
	rows, err := sqlc.New(repo.db).ListFeeds(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.Feed
	for _, row := range rows {
		out = append(out, *feedFromFields(
			row.ID, row.UserID, row.Url, row.Title, row.SourceType,
			row.InboundToken, row.Etag, row.LastModified, row.LastFetchedAt,
			row.LastError, row.ConsecutiveFailures, row.NotifiedAt,
			row.ExpiryDays, row.CreatedAt, row.UpdatedAt,
		))
	}
	return out, nil
}

// ListAll returns every pollable (rss/scrape) feed across all users.
func (repo *FeedsRepository) ListAll(ctx context.Context) ([]domain.Feed, error) {
	rows, err := sqlc.New(repo.db).ListAllFeeds(ctx)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.Feed
	for _, row := range rows {
		out = append(out, *feedFromFields(
			row.ID, row.UserID, row.Url, row.Title, row.SourceType,
			row.InboundToken, row.Etag, row.LastModified, row.LastFetchedAt,
			row.LastError, row.ConsecutiveFailures, row.NotifiedAt,
			row.ExpiryDays, row.CreatedAt, row.UpdatedAt,
		))
	}
	return out, nil
}

// ListUnhealthy returns every failing feed across all users.
func (repo *FeedsRepository) ListUnhealthy(ctx context.Context) ([]domain.Feed, error) {
	rows, err := sqlc.New(repo.db).ListUnhealthyFeeds(ctx)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.Feed
	for _, row := range rows {
		out = append(out, *feedFromFields(
			row.ID, row.UserID, row.Url, row.Title, row.SourceType,
			row.InboundToken, row.Etag, row.LastModified, row.LastFetchedAt,
			row.LastError, row.ConsecutiveFailures, row.NotifiedAt,
			row.ExpiryDays, row.CreatedAt, row.UpdatedAt,
		))
	}
	return out, nil
}

// GetByID returns a single feed scoped to its owner.
// Returns database.ErrResourceNotFound when no feed matches.
func (repo *FeedsRepository) GetByID(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) (*domain.Feed, error) {
	row, err := sqlc.New(repo.db).GetFeedByID(
		ctx, sqlc.GetFeedByIDParams{UserID: userID, ID: id},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return feedFromFields(
		row.ID, row.UserID, row.Url, row.Title, row.SourceType,
		row.InboundToken, row.Etag, row.LastModified, row.LastFetchedAt,
		row.LastError, row.ConsecutiveFailures, row.NotifiedAt,
		row.ExpiryDays, row.CreatedAt, row.UpdatedAt,
	), nil
}

// Insert creates a feed. A duplicate (user_id, url), or inbound_token for
// email feeds, maps to database.ErrResourceConflict.
func (repo *FeedsRepository) Insert(
	ctx context.Context,
	feed domain.Feed,
) (*domain.Feed, error) {
	var url *string
	if feed.URL != "" {
		url = &feed.URL
	}
	sourceType := feed.SourceType
	if sourceType == "" {
		sourceType = domain.FeedSourceRSS
	}

	row, err := sqlc.New(repo.db).InsertFeed(ctx, sqlc.InsertFeedParams{
		UserID:       feed.UserID,
		Url:          url,
		Title:        feed.Title,
		SourceType:   sourceType,
		InboundToken: feed.InboundToken,
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return feedFromFields(
		row.ID, row.UserID, row.Url, row.Title, row.SourceType,
		row.InboundToken, row.Etag, row.LastModified, row.LastFetchedAt,
		row.LastError, row.ConsecutiveFailures, row.NotifiedAt,
		row.ExpiryDays, row.CreatedAt, row.UpdatedAt,
	), nil
}

// GetByInboundTokenHash resolves an email feed by its token hash, unscoped
// (the webhook has no user). Returns database.ErrResourceNotFound if none.
func (repo *FeedsRepository) GetByInboundTokenHash(
	ctx context.Context,
	hash string,
) (*domain.Feed, error) {
	row, err := sqlc.New(repo.db).GetFeedByInboundTokenHash(ctx, hash)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return feedFromFields(
		row.ID, row.UserID, row.Url, row.Title, row.SourceType,
		row.InboundToken, row.Etag, row.LastModified, row.LastFetchedAt,
		row.LastError, row.ConsecutiveFailures, row.NotifiedAt,
		row.ExpiryDays, row.CreatedAt, row.UpdatedAt,
	), nil
}

// Update changes the feed's title and, when expiryDays is non-nil, its item
// lifetime in days (0 = never).
func (repo *FeedsRepository) Update(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	title string,
	expiryDays *int,
) error {
	var expiry pgtype.Int4
	if expiryDays != nil {
		//nolint:gosec // expiry days are small
		expiry = pgtype.Int4{Int32: int32(*expiryDays), Valid: true}
	}
	affected, err := sqlc.New(repo.db).UpdateFeed(ctx, sqlc.UpdateFeedParams{
		UserID:     userID,
		ID:         id,
		Title:      title,
		ExpiryDays: expiry,
	})
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if affected == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// Delete removes the feed; all its items cascade.
func (repo *FeedsRepository) Delete(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	affected, err := sqlc.New(repo.db).DeleteFeed(
		ctx, sqlc.DeleteFeedParams{UserID: userID, ID: id},
	)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if affected == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// SetFetchResult records a poll outcome: validators on success, the error on
// failure (validators kept). It bumps last_fetched_at and updates
// consecutive_failures, returning the row so the caller sees the streak.
func (repo *FeedsRepository) SetFetchResult(
	ctx context.Context,
	id uuid.UUID,
	etag, lastModified, fetchErr *string,
) (*domain.Feed, error) {
	row, err := sqlc.New(repo.db).SetFeedFetchResult(
		ctx, sqlc.SetFeedFetchResultParams{
			ID:           id,
			Etag:         etag,
			LastModified: lastModified,
			FetchError:   fetchErr,
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return feedFromFields(
		row.ID, row.UserID, row.Url, row.Title, row.SourceType,
		row.InboundToken, row.Etag, row.LastModified, row.LastFetchedAt,
		row.LastError, row.ConsecutiveFailures, row.NotifiedAt,
		row.ExpiryDays, row.CreatedAt, row.UpdatedAt,
	), nil
}

// MarkNotified records a sent problem email; called only after a successful
// send, so a failed one retries next poll.
func (repo *FeedsRepository) MarkNotified(ctx context.Context, id uuid.UUID) error {
	err := sqlc.New(repo.db).MarkFeedNotified(ctx, id)
	return postgres.PgxErrorToHTTPError(err)
}

// ClearNotified clears a feed's outstanding-problem marker.
func (repo *FeedsRepository) ClearNotified(ctx context.Context, id uuid.UUID) error {
	err := sqlc.New(repo.db).ClearFeedNotified(ctx, id)
	return postgres.PgxErrorToHTTPError(err)
}
