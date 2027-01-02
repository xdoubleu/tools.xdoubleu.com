package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/apps/feeds/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// RecordSignal stores one signal for an item the user owns. Returns
// database.ErrResourceNotFound when no owned item matches. A dismissed signal
// hides the item everywhere.
func (repo *ItemsRepository) RecordSignal(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
	kind string,
) error {
	affected, err := sqlc.New(repo.db).RecordSignal(ctx, sqlc.RecordSignalParams{
		UserID: userID,
		ID:     itemID,
		Kind:   kind,
	})
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if affected == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// Undismiss takes back the dismissals of an item the user owns. Returns
// database.ErrResourceNotFound when there are none.
func (repo *ItemsRepository) Undismiss(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
) error {
	affected, err := sqlc.New(repo.db).Undismiss(ctx, sqlc.UndismissParams{
		UserID: userID,
		ItemID: itemID,
	})
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if affected == 0 {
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
) (map[uuid.UUID]domain.SignalStat, map[string]domain.SignalStat, error) {
	rows, err := sqlc.New(repo.db).SignalStats(
		ctx, sqlc.SignalStatsParams{UserID: userID, At: since},
	)
	if err != nil {
		return nil, nil, postgres.PgxErrorToHTTPError(err)
	}

	feeds := map[uuid.UUID]domain.SignalStat{}
	topics := map[string]domain.SignalStat{}
	for _, row := range rows {
		fs := feeds[row.FeedID]
		addSignal(&fs, row.Kind, int(row.Count))
		feeds[row.FeedID] = fs
		if row.Topic != "" {
			ts := topics[row.Topic]
			addSignal(&ts, row.Kind, int(row.Count))
			topics[row.Topic] = ts
		}
	}
	return feeds, topics, nil
}

func addSignal(st *domain.SignalStat, kind string, n int) {
	switch kind {
	case domain.SignalOpened:
		st.Opened += n
	case domain.SignalRead:
		st.Read += n
	case domain.SignalDismissed:
		st.Dismissed += n
	}
}

// ListCuratedCandidates returns the user's visible unread items, newest
// first, leaving out ones already dismissed through a signal.
func (repo *ItemsRepository) ListCuratedCandidates(
	ctx context.Context,
	userID string,
	limit int,
) ([]domain.CuratedCandidate, error) {
	rows, err := sqlc.New(repo.db).ListCuratedCandidates(
		ctx, sqlc.ListCuratedCandidatesParams{
			UserID: userID,
			Limit:  int32(limit), //nolint:gosec // small caller limit
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.CuratedCandidate
	for _, row := range rows {
		out = append(out, domain.CuratedCandidate{
			Item: itemFromList(
				row.ID, row.FeedID, row.Guid, row.Title, row.SourceUrl,
				row.HasContent, row.PublishedAt, row.ReadAt, row.Bookmarked,
				row.ReadProgressPct, row.IngestError, row.CreatedAt,
				row.Categories, row.FilteredAt, row.FilteredRuleID,
				row.RestoredAt, row.ExpiredAt, row.ExpiresAt,
			),
			FeedTitle: row.FeedTitle,
			Summary:   row.Summary,
		})
	}
	return out, nil
}

// ListSignalUsers returns the users with a signal since the given time.
func (repo *ItemsRepository) ListSignalUsers(
	ctx context.Context,
	since time.Time,
) ([]string, error) {
	out, err := sqlc.New(repo.db).ListSignalUsers(ctx, since)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// ListExpirableOlderThan returns the user's quiet-expirable items that arrived
// before the cutoff, oldest first.
func (repo *ItemsRepository) ListExpirableOlderThan(
	ctx context.Context,
	userID string,
	cutoff time.Time,
	limit int,
) ([]domain.Item, error) {
	rows, err := sqlc.New(repo.db).ListExpirableOlderThan(
		ctx, sqlc.ListExpirableOlderThanParams{
			UserID:    userID,
			CreatedAt: cutoff,
			Limit:     int32(limit + 1), //nolint:gosec // small caller limit
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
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
	return out, nil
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
	done, err := sqlc.New(repo.db).ExpireIDs(ctx, ids)
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}
	return done, nil
}
