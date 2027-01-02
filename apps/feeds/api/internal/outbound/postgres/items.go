package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/apps/feeds/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/pagination"
)

// ItemsRepository stores ingested feed entries and each feed's seen set.
type ItemsRepository struct {
	db postgres.DB
}

// expiresAt turns the query's zero-time sentinel into nil.
func expiresAt(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// itemFromList builds an item from a list-column row, leaving ContentHTML
// empty.
func itemFromList(
	id, feedID uuid.UUID,
	guid, title, sourceURL string,
	hasContent bool,
	publishedAt time.Time,
	readAt *time.Time,
	bookmarked bool,
	readProgressPct int16,
	ingestError *string,
	createdAt time.Time,
	categories []string,
	filteredAt *time.Time,
	filteredRuleID *uuid.UUID,
	restoredAt, expiredAt *time.Time,
	expires time.Time,
) domain.Item {
	return domain.Item{
		ID:              id,
		FeedID:          feedID,
		GUID:            guid,
		Title:           title,
		SourceURL:       sourceURL,
		ContentHTML:     "",
		HasContent:      hasContent,
		FilterRule:      nil,
		PublishedAt:     publishedAt,
		ReadAt:          readAt,
		Bookmarked:      bookmarked,
		ReadProgressPct: int(readProgressPct),
		IngestError:     ingestError,
		CreatedAt:       createdAt,
		Categories:      categories,
		FilteredAt:      filteredAt,
		FilteredRuleID:  filteredRuleID,
		RestoredAt:      restoredAt,
		ExpiredAt:       expiredAt,
		ExpiresAt:       expiresAt(expires),
	}
}

// FilterNewGUIDs returns the subset of guids with no feeds.items row yet,
// preserving input order.
func (repo *ItemsRepository) FilterNewGUIDs(
	ctx context.Context,
	feedID uuid.UUID,
	guids []string,
) ([]string, error) {
	if len(guids) == 0 {
		return nil, nil
	}
	out, err := sqlc.New(repo.db).FilterNewGUIDs(
		ctx, sqlc.FilterNewGUIDsParams{FeedID: feedID, Column2: guids},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// ExistingTitles returns the lowercased, trimmed titles from titles that a
// feeds.items row in the feed already has. Callers pass normalized titles.
func (repo *ItemsRepository) ExistingTitles(
	ctx context.Context,
	feedID uuid.UUID,
	titles []string,
) (map[string]bool, error) {
	out := map[string]bool{}
	if len(titles) == 0 {
		return out, nil
	}
	rows, err := sqlc.New(repo.db).ExistingTitles(
		ctx, sqlc.ExistingTitlesParams{FeedID: feedID, Column2: titles},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	for _, t := range rows {
		out[t] = true
	}
	return out, nil
}

// Insert stores an item, or an error row with ingest_error set. A duplicate
// (feed_id, guid) re-opens the existing item instead: polling pre-filters
// seen guids, so this only happens when an email is resent on purpose.
func (repo *ItemsRepository) Insert(
	ctx context.Context,
	item domain.Item,
) error {
	var publishedAt *time.Time
	if !item.PublishedAt.IsZero() {
		publishedAt = &item.PublishedAt
	}

	err := sqlc.New(repo.db).InsertItem(ctx, sqlc.InsertItemParams{
		FeedID:         item.FeedID,
		Guid:           item.GUID,
		Title:          item.Title,
		SourceUrl:      item.SourceURL,
		ContentHtml:    item.ContentHTML,
		PublishedAt:    publishedAt,
		IngestError:    item.IngestError,
		Categories:     nonNilCategories(item.Categories),
		FilteredAt:     item.FilteredAt,
		FilteredRuleID: item.FilteredRuleID,
	})
	return postgres.PgxErrorToHTTPError(err)
}

// insertManyChunk bounds rows per statement under Postgres' 65535 parameter cap.
const insertManyChunk = 5000

// InsertMany stores items like Insert, in multi-row statements. GUIDs must be
// unique per feed within items: one statement cannot upsert a row twice.
func (repo *ItemsRepository) InsertMany(
	ctx context.Context,
	items []domain.Item,
) error {
	for start := 0; start < len(items); start += insertManyChunk {
		end := min(start+insertManyChunk, len(items))
		if err := repo.insertChunk(ctx, items[start:end]); err != nil {
			return err
		}
	}
	return nil
}

// insertItemPayload is one row of InsertItems' JSON payload.
type insertItemPayload struct {
	FeedID         uuid.UUID  `json:"feed_id"`
	GUID           string     `json:"guid"`
	Title          string     `json:"title"`
	SourceURL      string     `json:"source_url"`
	ContentHTML    string     `json:"html"`
	PublishedAt    *time.Time `json:"published_at"`
	IngestError    *string    `json:"ingest_error"`
	Categories     []string   `json:"categories"`
	FilteredAt     *time.Time `json:"filtered_at"`
	FilteredRuleID *uuid.UUID `json:"filtered_rule_id"`
}

func (repo *ItemsRepository) insertChunk(
	ctx context.Context,
	items []domain.Item,
) error {
	payload := make([]insertItemPayload, len(items))
	for i, item := range items {
		var publishedAt *time.Time
		if !item.PublishedAt.IsZero() {
			publishedAt = &item.PublishedAt
		}
		payload[i] = insertItemPayload{
			FeedID: item.FeedID, GUID: item.GUID, Title: item.Title,
			SourceURL: item.SourceURL, ContentHTML: item.ContentHTML,
			PublishedAt: publishedAt, IngestError: item.IngestError,
			Categories: nonNilCategories(item.Categories),
			FilteredAt: item.FilteredAt, FilteredRuleID: item.FilteredRuleID,
		}
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	err = sqlc.New(repo.db).InsertItems(ctx, encoded)
	return postgres.PgxErrorToHTTPError(err)
}

// FillMissingCategories sets categories (guid -> labels) on the feed's
// stored items whose categories are still empty, in one statement.
func (repo *ItemsRepository) FillMissingCategories(
	ctx context.Context,
	feedID uuid.UUID,
	categories map[string][]string,
) error {
	if len(categories) == 0 {
		return nil
	}
	payload, err := json.Marshal(categories)
	if err != nil {
		return err
	}
	err = sqlc.New(repo.db).FillMissingCategories(
		ctx, sqlc.FillMissingCategoriesParams{FeedID: feedID, Column2: payload},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// nonNilCategories maps nil to empty: pgx encodes a nil slice as NULL.
func nonNilCategories(categories []string) []string {
	if categories == nil {
		return []string{}
	}
	return categories
}

// Update partially updates an item, scoped to its owner; nil leaves a column
// unchanged. read sets or clears read_at; readProgressPct only increases.
// Returns database.ErrResourceNotFound when no owned item matches.
func (repo *ItemsRepository) Update(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
	read, bookmarked *bool,
	readProgressPct *int32,
) (*domain.Item, error) {
	var progress pgtype.Int2
	if readProgressPct != nil {
		//nolint:gosec // read progress is 0-100
		progress = pgtype.Int2{Int16: int16(*readProgressPct), Valid: true}
	}
	row, err := sqlc.New(repo.db).UpdateItem(ctx, sqlc.UpdateItemParams{
		UserID:     userID,
		ID:         itemID,
		Read:       read,
		Bookmarked: bookmarked,
		Progress:   progress,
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

// GetByIDForUser returns one owned item including its body — the only read
// of content_html. Returns database.ErrResourceNotFound when none matches.
func (repo *ItemsRepository) GetByIDForUser(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
) (*domain.Item, error) {
	row, err := sqlc.New(repo.db).GetItemByIDForUser(
		ctx, sqlc.GetItemByIDForUserParams{UserID: userID, ID: itemID},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	item := itemFromList(
		row.ID, row.FeedID, row.Guid, row.Title, row.SourceUrl, true,
		row.PublishedAt, row.ReadAt, row.Bookmarked, row.ReadProgressPct,
		row.IngestError, row.CreatedAt, row.Categories, row.FilteredAt,
		row.FilteredRuleID, row.RestoredAt, row.ExpiredAt, row.ExpiresAt,
	)
	item.ContentHTML = row.ContentHtml
	item.HasContent = row.ContentHtml != ""
	return &item, nil
}

// ListByUser returns a page of the user's non-dismissed, unfiltered,
// successfully ingested items, newest first, excluding error/skip dedup
// markers.
// unreadOnly, feedID and bookmarkedOnly narrow the results.
func (repo *ItemsRepository) ListByUser(
	ctx context.Context,
	userID string,
	limit, offset int32,
	unreadOnly bool,
	feedID *uuid.UUID,
	bookmarkedOnly bool,
) ([]domain.Item, bool, error) {
	safeLimit, sqlLimit := pagination.Clamp(limit)

	rows, err := sqlc.New(repo.db).ListItemsByUser(ctx, sqlc.ListItemsByUserParams{
		UserID:  userID,
		Limit:   int32(sqlLimit), //nolint:gosec // pagination clamps the limit
		Offset:  offset,
		Column4: unreadOnly,
		Column5: bookmarkedOnly,
		FeedID:  feedID,
	})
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

// CountUnread counts the user's non-dismissed, unfiltered, ingested, unread
// items.
func (repo *ItemsRepository) CountUnread(
	ctx context.Context,
	userID string,
) (int, error) {
	count, err := sqlc.New(repo.db).CountUnread(ctx, userID)
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}
	return int(count), nil
}

// RecentPublishedAt returns the publish times of the feed's most recent
// unfiltered ingested items, newest first.
func (repo *ItemsRepository) RecentPublishedAt(
	ctx context.Context,
	feedID uuid.UUID,
	limit int,
) ([]time.Time, error) {
	out, err := sqlc.New(repo.db).RecentPublishedAt(
		ctx, sqlc.RecentPublishedAtParams{
			FeedID: feedID, Limit: int32(limit), //nolint:gosec // small caller limit
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// Stats aggregates unfiltered items per feed: item count, average interval
// (0 below 2 items), read rate, and average read completion.
func (repo *ItemsRepository) Stats(
	ctx context.Context,
	userID string,
) ([]domain.FeedStats, error) {
	rows, err := sqlc.New(repo.db).FeedStats(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.FeedStats
	for _, row := range rows {
		out = append(out, domain.FeedStats{
			FeedID:             row.ID,
			FeedTitle:          row.Title,
			ItemCount:          int(row.ItemCount),
			AvgIntervalHours:   row.AvgIntervalHours,
			ReadRate:           row.ReadRate,
			AvgReadProgressPct: row.AvgReadProgressPct,
		})
	}
	return out, nil
}

// ItemsPerDay buckets the user's unfiltered items by ingest day since the
// given time; created_at is used since published_at can be backdated or
// missing.
func (repo *ItemsRepository) ItemsPerDay(
	ctx context.Context,
	userID string,
	since time.Time,
) ([]domain.DayCount, error) {
	rows, err := sqlc.New(repo.db).ItemsPerDay(
		ctx, sqlc.ItemsPerDayParams{UserID: userID, CreatedAt: since},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.DayCount
	for _, row := range rows {
		out = append(out, domain.DayCount{Day: row.Day, Count: int(row.Count)})
	}
	return out, nil
}

// SearchByUser returns the user's items whose title contains query, newest first.
func (repo *ItemsRepository) SearchByUser(
	ctx context.Context, userID, query string, limit int32,
) ([]domain.Item, error) {
	rows, err := sqlc.New(repo.db).SearchItemsByUser(ctx, sqlc.SearchItemsByUserParams{
		UserID: userID,
		Query:  query,
		Limit:  limit,
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	out := make([]domain.Item, 0, len(rows))
	for _, row := range rows {
		//nolint:exhaustruct // only the fields a link choice needs
		out = append(out, domain.Item{ID: row.ID, Title: row.Title})
	}
	return out, nil
}
