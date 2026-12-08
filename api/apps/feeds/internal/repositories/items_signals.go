package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/internal/models"
	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

// summaryExpr is the first 240 characters of an item's body as plain text.
const summaryExpr = `left(btrim(regexp_replace(regexp_replace(
	left(i.content_html, 4000), '<[^>]*>', ' ', 'g'), '\s+', ' ', 'g')), 240)`

// RecordSignal stores one signal for an item the user owns. Returns
// database.ErrResourceNotFound when no owned item matches. A dismissed signal
// also sets items.dismissed so every surface hides the item.
func (repo *ItemsRepository) RecordSignal(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
	kind string,
) error {
	tag, err := repo.db.Exec(ctx, `
		WITH hidden AS (
		    UPDATE feeds.items i SET dismissed = true
		    FROM feeds.feeds f
		    WHERE $3 = 'dismissed' AND f.id = i.feed_id
		      AND f.user_id = $1 AND i.id = $2
		)
		INSERT INTO feeds.item_signals (user_id, item_id, feed_id, topic, kind)
		SELECT f.user_id, i.id, i.feed_id, lower(coalesce(i.categories[1], '')), $3
		FROM feeds.items i
		JOIN feeds.feeds f ON f.id = i.feed_id
		WHERE f.user_id = $1 AND i.id = $2
	`, userID, itemID, kind)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if tag.RowsAffected() == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// SignalStats returns the user's signal counts since the given time, per
// feed and per topic.
func (repo *ItemsRepository) SignalStats(
	ctx context.Context,
	userID string,
	since time.Time,
) (map[uuid.UUID]models.SignalStat, map[string]models.SignalStat, error) {
	rows, err := repo.db.Query(ctx, `
		SELECT feed_id, topic, kind, count(*)
		FROM feeds.item_signals
		WHERE user_id = $1 AND at >= $2
		GROUP BY feed_id, topic, kind
	`, userID, since)
	if err != nil {
		return nil, nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	feeds := map[uuid.UUID]models.SignalStat{}
	topics := map[string]models.SignalStat{}
	for rows.Next() {
		var (
			feedID      uuid.UUID
			topic, kind string
			n           int
		)
		if err = rows.Scan(&feedID, &topic, &kind, &n); err != nil {
			return nil, nil, postgres.PgxErrorToHTTPError(err)
		}
		fs := feeds[feedID]
		addSignal(&fs, kind, n)
		feeds[feedID] = fs
		if topic != "" {
			ts := topics[topic]
			addSignal(&ts, kind, n)
			topics[topic] = ts
		}
	}
	if err = rows.Err(); err != nil {
		return nil, nil, postgres.PgxErrorToHTTPError(err)
	}
	return feeds, topics, nil
}

func addSignal(st *models.SignalStat, kind string, n int) {
	switch kind {
	case models.SignalOpened:
		st.Opened += n
	case models.SignalRead:
		st.Read += n
	case models.SignalDismissed:
		st.Dismissed += n
	}
}

// queryCandidates reads itemListColumns rows followed by feed title and summary.
func (repo *ItemsRepository) queryCandidates(
	ctx context.Context,
	query string,
	args ...any,
) ([]models.CuratedCandidate, error) {
	rows, err := repo.db.Query(ctx, query, args...)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	var out []models.CuratedCandidate
	for rows.Next() {
		var c models.CuratedCandidate
		item, scanErr := scanListItem(rows, &c.FeedTitle, &c.Summary)
		if scanErr != nil {
			return nil, postgres.PgxErrorToHTTPError(scanErr)
		}
		c.Item = *item
		out = append(out, c)
	}
	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return out, nil
}

// ListCuratedCandidates returns the user's visible unread items, newest
// first, leaving out ones already dismissed through a signal.
func (repo *ItemsRepository) ListCuratedCandidates(
	ctx context.Context,
	userID string,
	limit int,
) ([]models.CuratedCandidate, error) {
	return repo.queryCandidates(ctx, `
		SELECT `+itemListColumns+`, f.title, `+summaryExpr+`
		FROM feeds.items i
		JOIN feeds.feeds f ON f.id = i.feed_id
		WHERE f.user_id = $1 AND i.ingest_error IS NULL AND i.dismissed = false
		  AND i.filtered_at IS NULL AND i.expired_at IS NULL
		  AND i.read_at IS NULL
		  AND NOT EXISTS (
		    SELECT 1 FROM feeds.item_signals s
		    WHERE s.item_id = i.id AND s.kind = 'dismissed')
		ORDER BY i.published_at DESC, i.created_at DESC
		LIMIT $2
	`, userID, limit)
}

// ListSignalUsers returns the users with a signal since the given time.
func (repo *ItemsRepository) ListSignalUsers(
	ctx context.Context,
	since time.Time,
) ([]string, error) {
	rows, err := repo.db.Query(ctx,
		`SELECT DISTINCT user_id FROM feeds.item_signals WHERE at >= $1`, since)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		out = append(out, id)
	}
	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return out, nil
}

// ListExpirableOlderThan returns the user's expirable items that arrived
// before the cutoff, oldest first.
func (repo *ItemsRepository) ListExpirableOlderThan(
	ctx context.Context,
	userID string,
	cutoff time.Time,
	limit int,
) ([]models.Item, error) {
	items, _, err := repo.queryItemPage(ctx, limit, `
		SELECT `+itemListColumns+`
		FROM feeds.items i
		JOIN feeds.feeds f ON f.id = i.feed_id
		WHERE f.user_id = $1 AND `+expirableCond+` AND i.created_at < $2
		ORDER BY i.created_at
		LIMIT $3
	`, userID, cutoff, limit+1)
	return items, err
}

// ExpireIDs hides the given items that are still expirable and returns how
// many it hid.
func (repo *ItemsRepository) ExpireIDs(
	ctx context.Context,
	ids []uuid.UUID,
) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	tag, err := repo.db.Exec(ctx, `
		UPDATE feeds.items i
		SET expired_at = now()
		FROM feeds.feeds f
		WHERE i.feed_id = f.id AND `+expirableCond+` AND i.id = ANY($1)
	`, ids)
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}
	return tag.RowsAffected(), nil
}
