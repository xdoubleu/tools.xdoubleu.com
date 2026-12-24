package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/pagination"
)

// ItemsRepository stores ingested feed entries and each feed's seen set.
type ItemsRepository struct {
	db postgres.DB
}

// notDismissedCond holds for an item with no dismissed signal. Needs the
// items alias i.
const notDismissedCond = `NOT EXISTS (
	SELECT 1 FROM feeds.item_signals s
	WHERE s.item_id = i.id AND s.kind = 'dismissed')`

// quietExpirableCond holds for an item the quiet expiry may hide whatever its
// feed's lifetime: unread, non-bookmarked, undismissed, unfiltered, never
// restored. Needs the items alias i.
const quietExpirableCond = `i.read_at IS NULL
	AND NOT i.bookmarked AND ` + notDismissedCond + ` AND i.filtered_at IS NULL
	AND i.restored_at IS NULL AND i.expired_at IS NULL
	AND i.ingest_error IS NULL`

// expirableCond holds for an item the lifetime expiry may hide: a
// quietExpirableCond item on a feed with a lifetime. Needs the items alias i
// and feeds alias f.
const expirableCond = `f.expiry_days > 0 AND ` + quietExpirableCond

// expiresAtExpr is an item's expiry time, NULL when it never expires.
const expiresAtExpr = `CASE WHEN ` + expirableCond + `
	THEN i.created_at + make_interval(days => f.expiry_days) END`

// itemColumns includes the article body; only GetByIDForUser may use it.
// wide-text: single-row
const itemColumns = `i.id, i.feed_id, i.guid, i.title, i.source_url,
	i.content_html, i.published_at, i.read_at, i.bookmarked,
	i.read_progress_pct, i.ingest_error, i.created_at, i.categories,
	i.filtered_at, i.filtered_rule_id, i.restored_at, i.expired_at,
	` + expiresAtExpr

// itemListColumns replaces the body with a has-content boolean. Every
// multi-row read and RETURNING clause must use it: bodies are tens of MB per
// page and exhaust database egress.
const itemListColumns = `i.id, i.feed_id, i.guid, i.title, i.source_url,
	i.content_html <> '', i.published_at, i.read_at, i.bookmarked,
	i.read_progress_pct, i.ingest_error, i.created_at, i.categories,
	i.filtered_at, i.filtered_rule_id, i.restored_at, i.expired_at,
	` + expiresAtExpr

// scanItem scans an itemColumns row, deriving HasContent.
func scanItem(row pgx.Row) (*domain.Item, error) {
	item, err := scanItemInto(row, func(i *domain.Item) any { return &i.ContentHTML })
	if err != nil {
		return nil, err
	}
	item.HasContent = item.ContentHTML != ""
	return item, nil
}

// scanListItem scans an itemListColumns row, leaving ContentHTML empty.
func scanListItem(row pgx.Row, extra ...any) (*domain.Item, error) {
	return scanItemInto(
		row,
		func(i *domain.Item) any { return &i.HasContent },
		extra...)
}

// scanItemInto holds the column order shared by both column lists; extra
// receives any columns selected after them.
func scanItemInto(
	row pgx.Row,
	contentTarget func(*domain.Item) any,
	extra ...any,
) (*domain.Item, error) {
	var item domain.Item
	dest := append([]any{
		&item.ID,
		&item.FeedID,
		&item.GUID,
		&item.Title,
		&item.SourceURL,
		contentTarget(&item),
		&item.PublishedAt,
		&item.ReadAt,
		&item.Bookmarked,
		&item.ReadProgressPct,
		&item.IngestError,
		&item.CreatedAt,
		&item.Categories,
		&item.FilteredAt,
		&item.FilteredRuleID,
		&item.RestoredAt,
		&item.ExpiredAt,
		&item.ExpiresAt,
	}, extra...)
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}
	return &item, nil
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
	query := `
		SELECT g.guid
		FROM unnest($2::text[]) WITH ORDINALITY AS g (guid, ord)
		WHERE NOT EXISTS (
		    SELECT 1 FROM feeds.items i
		    WHERE i.feed_id = $1 AND i.guid = g.guid
		)
		ORDER BY g.ord
	`
	rows, err := repo.db.Query(ctx, query, feedID, guids)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var g string
		if scanErr := rows.Scan(&g); scanErr != nil {
			return nil, postgres.PgxErrorToHTTPError(scanErr)
		}
		out = append(out, g)
	}
	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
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
	rows, err := repo.db.Query(ctx, `
		SELECT DISTINCT lower(btrim(title))
		FROM feeds.items
		WHERE feed_id = $1 AND lower(btrim(title)) = ANY($2::text[])
	`, feedID, titles)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	for rows.Next() {
		var t string
		if scanErr := rows.Scan(&t); scanErr != nil {
			return nil, postgres.PgxErrorToHTTPError(scanErr)
		}
		out[t] = true
	}
	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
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

	query := `
		INSERT INTO feeds.items
			(feed_id, guid, title, source_url, content_html, published_at,
			 ingest_error, categories, filtered_at, filtered_rule_id)
		VALUES ($1, $2, $3, $4, $5, COALESCE($6, now()), $7, $8, $9, $10)
		ON CONFLICT (feed_id, guid) DO UPDATE SET
			read_at = NULL
	`
	_, err := repo.db.Exec(
		ctx, query,
		item.FeedID, item.GUID, item.Title, item.SourceURL, item.ContentHTML,
		publishedAt, item.IngestError, nonNilCategories(item.Categories),
		item.FilteredAt, item.FilteredRuleID,
	)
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

func (repo *ItemsRepository) insertChunk(
	ctx context.Context,
	items []domain.Item,
) error {
	const (
		cols         = 10
		publishedCol = 6 // position of published_at in the column list
	)
	var sb strings.Builder
	sb.WriteString(`
		INSERT INTO feeds.items
			(feed_id, guid, title, source_url, content_html, published_at,
			 ingest_error, categories, filtered_at, filtered_rule_id)
		VALUES `)
	args := make([]any, 0, len(items)*cols)
	for i, item := range items {
		var publishedAt *time.Time
		if !item.PublishedAt.IsZero() {
			publishedAt = &item.PublishedAt
		}
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteByte('(')
		for c := 1; c <= cols; c++ {
			if c > 1 {
				sb.WriteString(", ")
			}
			p := i*cols + c
			if c == publishedCol {
				fmt.Fprintf(&sb, "COALESCE($%d, now())", p)
			} else {
				fmt.Fprintf(&sb, "$%d", p)
			}
		}
		sb.WriteByte(')')
		args = append(args,
			item.FeedID, item.GUID, item.Title, item.SourceURL, item.ContentHTML,
			publishedAt, item.IngestError, nonNilCategories(item.Categories),
			item.FilteredAt, item.FilteredRuleID)
	}
	sb.WriteString(`
		ON CONFLICT (feed_id, guid) DO UPDATE SET
			read_at = NULL`)
	_, err := repo.db.Exec(ctx, sb.String(), args...)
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
	query := `
		UPDATE feeds.items i
		SET categories = ARRAY(SELECT jsonb_array_elements_text(c.labels))
		FROM jsonb_each($2::jsonb) AS c (guid, labels)
		WHERE i.feed_id = $1 AND i.guid = c.guid AND i.categories = '{}'
		  AND jsonb_array_length(c.labels) > 0
	`
	_, err = repo.db.Exec(ctx, query, feedID, payload)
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
	query := `
		UPDATE feeds.items i
		SET read_at = CASE
		        WHEN $3::bool IS NULL THEN i.read_at
		        WHEN $3::bool THEN now()
		        ELSE NULL
		      END,
		    bookmarked = COALESCE($4, i.bookmarked),
		    read_progress_pct = GREATEST(
		        i.read_progress_pct, COALESCE($5, i.read_progress_pct)
		    )
		FROM feeds.feeds f
		WHERE i.feed_id = f.id AND f.user_id = $1 AND i.id = $2
		RETURNING ` + itemListColumns
	item, err := scanListItem(repo.db.QueryRow(
		ctx, query, userID, itemID, read, bookmarked, readProgressPct,
	))
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return item, nil
}

// GetByIDForUser returns one owned item including its body — the only read
// of content_html. Returns database.ErrResourceNotFound when none matches.
func (repo *ItemsRepository) GetByIDForUser(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
) (*domain.Item, error) {
	// wide-text: single-row
	query := `
		SELECT ` + itemColumns + `
		FROM feeds.items i
		JOIN feeds.feeds f ON f.id = i.feed_id
		WHERE f.user_id = $1 AND i.id = $2
	`
	item, err := scanItem(repo.db.QueryRow(ctx, query, userID, itemID))
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return item, nil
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

	query := `
		SELECT ` + itemListColumns + `
		FROM feeds.items i
		JOIN feeds.feeds f ON f.id = i.feed_id
		WHERE f.user_id = $1 AND i.ingest_error IS NULL
		  AND ` + notDismissedCond + `
		  AND i.filtered_at IS NULL AND i.expired_at IS NULL
		  AND ($4::bool = false OR i.read_at IS NULL)
		  AND ($5::uuid IS NULL OR i.feed_id = $5)
		  AND ($6::bool = false OR i.bookmarked = true)
		ORDER BY i.published_at DESC, i.created_at DESC
		LIMIT $2 OFFSET $3
	`
	rows, err := repo.db.Query(
		ctx, query, userID, sqlLimit, offset, unreadOnly, feedID, bookmarkedOnly,
	)
	if err != nil {
		return nil, false, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	var out []domain.Item
	for rows.Next() {
		item, scanErr := scanListItem(rows)
		if scanErr != nil {
			return nil, false, postgres.PgxErrorToHTTPError(scanErr)
		}
		out = append(out, *item)
	}
	if err = rows.Err(); err != nil {
		return nil, false, postgres.PgxErrorToHTTPError(err)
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
	var count int
	err := repo.db.QueryRow(ctx, `
		SELECT count(*)
		FROM feeds.items i
		JOIN feeds.feeds f ON f.id = i.feed_id
		WHERE f.user_id = $1 AND i.ingest_error IS NULL
		  AND `+notDismissedCond+`
		  AND i.read_at IS NULL AND i.filtered_at IS NULL
		  AND i.expired_at IS NULL
	`, userID).Scan(&count)
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}
	return count, nil
}

// RecentPublishedAt returns the publish times of the feed's most recent
// unfiltered ingested items, newest first.
func (repo *ItemsRepository) RecentPublishedAt(
	ctx context.Context,
	feedID uuid.UUID,
	limit int,
) ([]time.Time, error) {
	query := `
		SELECT published_at
		FROM feeds.items
		WHERE feed_id = $1 AND ingest_error IS NULL AND filtered_at IS NULL
		ORDER BY published_at DESC
		LIMIT $2
	`
	rows, err := repo.db.Query(ctx, query, feedID, limit)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	var out []time.Time
	for rows.Next() {
		var t time.Time
		if scanErr := rows.Scan(&t); scanErr != nil {
			return nil, postgres.PgxErrorToHTTPError(scanErr)
		}
		out = append(out, t)
	}
	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return out, nil
}

// Stats aggregates unfiltered items per feed: item count, average interval
// (0 below 2 items), read rate, and average read completion.
func (repo *ItemsRepository) Stats(
	ctx context.Context,
	userID string,
) ([]domain.FeedStats, error) {
	query := `
		WITH gaps AS (
			SELECT
				feed_id,
				EXTRACT(EPOCH FROM (
					published_at - LAG(published_at) OVER (
						PARTITION BY feed_id ORDER BY published_at
					)
				)) / 3600.0 AS gap_hours
			FROM feeds.items
			WHERE ingest_error IS NULL AND filtered_at IS NULL
			  AND expired_at IS NULL
		),
		avg_gaps AS (
			SELECT feed_id, AVG(gap_hours) AS avg_interval_hours
			FROM gaps
			WHERE gap_hours IS NOT NULL
			GROUP BY feed_id
		)
		SELECT
			f.id,
			f.title,
			COUNT(i.id),
			COALESCE(ag.avg_interval_hours, 0),
			COALESCE(AVG(CASE WHEN i.read_at IS NOT NULL THEN 1 ELSE 0 END), 0),
			COALESCE(AVG(i.read_progress_pct), 0)
		FROM feeds.feeds f
		LEFT JOIN feeds.items i ON i.feed_id = f.id AND i.ingest_error IS NULL
		    AND i.filtered_at IS NULL AND i.expired_at IS NULL
		LEFT JOIN avg_gaps ag ON ag.feed_id = f.id
		WHERE f.user_id = $1
		GROUP BY f.id, f.title, ag.avg_interval_hours
		ORDER BY f.title, f.url
	`
	rows, err := repo.db.Query(ctx, query, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	var out []domain.FeedStats
	for rows.Next() {
		var s domain.FeedStats
		if scanErr := rows.Scan(
			&s.FeedID, &s.FeedTitle, &s.ItemCount,
			&s.AvgIntervalHours, &s.ReadRate, &s.AvgReadProgressPct,
		); scanErr != nil {
			return nil, postgres.PgxErrorToHTTPError(scanErr)
		}
		out = append(out, s)
	}
	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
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
	query := `
		SELECT date_trunc('day', i.created_at) AS day, COUNT(*)
		FROM feeds.items i
		JOIN feeds.feeds f ON f.id = i.feed_id
		WHERE f.user_id = $1 AND i.ingest_error IS NULL AND i.filtered_at IS NULL
		  AND i.created_at >= $2
		GROUP BY day
		ORDER BY day
	`
	rows, err := repo.db.Query(ctx, query, userID, since)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	var out []domain.DayCount
	for rows.Next() {
		var d domain.DayCount
		if scanErr := rows.Scan(&d.Day, &d.Count); scanErr != nil {
			return nil, postgres.PgxErrorToHTTPError(scanErr)
		}
		out = append(out, d)
	}
	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return out, nil
}
