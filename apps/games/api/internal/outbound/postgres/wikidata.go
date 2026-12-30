package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

type WikidataRepository struct {
	db postgres.DB
}

// SteamAppIDs returns every Steam app id owned or wishlisted by any user.
func (repo *WikidataRepository) SteamAppIDs(ctx context.Context) ([]int, error) {
	rows, err := sqlc.New(repo.db).SteamAppIDs(ctx)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	ids := make([]int, 0, len(rows))
	for _, id := range rows {
		ids = append(ids, int(id))
	}
	return ids, nil
}

// Upsert stores rows, stamping them fetchedAt.
func (repo *WikidataRepository) Upsert(
	ctx context.Context,
	rows []domain.WikidataSeries,
	fetchedAt time.Time,
) error {
	if len(rows) == 0 {
		return nil
	}
	n := len(rows)
	ids := make([]int64, n)
	qids := make([]string, n)
	seriesQIDs := make([]string, n)
	labels := make([]string, n)
	positions := make([]string, n)
	for i, r := range rows {
		ids[i] = int64(r.SteamAppID)
		qids[i] = r.QID
		seriesQIDs[i] = r.SeriesQID
		labels[i] = r.SeriesLabel
		positions[i] = r.Position
	}

	_, err := repo.db.Exec(ctx, `
		INSERT INTO games.wikidata_series
			(steam_app_id, wikidata_qid, series_qid, series_label, position, fetched_at)
		SELECT id, qid, sqid, label, pos, $6
		FROM unnest($1::bigint[], $2::text[], $3::text[], $4::text[], $5::text[])
			AS t(id, qid, sqid, label, pos)
		ON CONFLICT (steam_app_id) DO UPDATE SET
			wikidata_qid = EXCLUDED.wikidata_qid,
			series_qid = EXCLUDED.series_qid,
			series_label = EXCLUDED.series_label,
			position = EXCLUDED.position,
			fetched_at = EXCLUDED.fetched_at
	`, ids, qids, seriesQIDs, labels, positions, fetchedAt)
	return postgres.PgxErrorToHTTPError(err)
}

// Get returns the stored row for one app id, or false if never fetched.
func (repo *WikidataRepository) Get(
	ctx context.Context,
	steamAppID int,
) (domain.WikidataSeries, bool, error) {
	var r domain.WikidataSeries
	row, err := sqlc.New(repo.db).GetWikidataSeries(ctx, int64(steamAppID))
	if errors.Is(err, pgx.ErrNoRows) {
		return r, false, nil
	}
	if err != nil {
		return r, false, postgres.PgxErrorToHTTPError(err)
	}
	r = domain.WikidataSeries{
		SteamAppID:  int(row.SteamAppID),
		QID:         row.WikidataQid,
		SeriesQID:   row.SeriesQid,
		SeriesLabel: row.SeriesLabel,
		Position:    row.Position,
	}
	return r, true, nil
}

// Gaps returns the user's library games whose Wikidata lookup found no item,
// no series, or a series without a position. Games not yet looked up are
// skipped.
func (repo *WikidataRepository) Gaps(
	ctx context.Context,
	userID string,
) ([]domain.WikidataGap, error) {
	rows, err := sqlc.New(repo.db).GetWikidataGaps(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	gaps := make([]domain.WikidataGap, 0, len(rows))
	for _, row := range rows {
		gaps = append(gaps, domain.WikidataGap{
			GameID:      int(row.ID),
			Name:        row.Name,
			QID:         row.WikidataQid,
			SeriesQID:   row.SeriesQid,
			SeriesLabel: row.SeriesLabel,
			Gap:         row.Gap,
		})
	}
	return gaps, nil
}
