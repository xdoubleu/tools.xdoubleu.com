package repositories

import (
	"context"
	"time"

	"tools.xdoubleu.com/apps/games/internal/models"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

// WikidataSeries is one stored series lookup.
type WikidataSeries struct {
	SteamAppID  int
	QID         string
	SeriesQID   string
	SeriesLabel string
	Position    string
}

type WikidataRepository struct {
	db postgres.DB
}

// SteamAppIDs returns every Steam app id owned or wishlisted by any user.
func (repo *WikidataRepository) SteamAppIDs(ctx context.Context) ([]int, error) {
	rows, err := repo.db.Query(ctx, `
		SELECT id FROM games.steam_games
		UNION
		SELECT game_id FROM games.steam_wishlist
		ORDER BY 1
	`)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	ids := []int{}
	for rows.Next() {
		var id int
		if err = rows.Scan(&id); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return ids, nil
}

// Upsert stores rows, stamping them fetchedAt.
func (repo *WikidataRepository) Upsert(
	ctx context.Context,
	rows []WikidataSeries,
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
) (WikidataSeries, bool, error) {
	var r WikidataSeries
	rows, err := repo.db.Query(ctx, `
		SELECT steam_app_id, wikidata_qid, series_qid, series_label, position
		FROM games.wikidata_series WHERE steam_app_id = $1
	`, steamAppID)
	if err != nil {
		return r, false, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()
	if !rows.Next() {
		return r, false, postgres.PgxErrorToHTTPError(rows.Err())
	}
	err = rows.Scan(&r.SteamAppID, &r.QID, &r.SeriesQID, &r.SeriesLabel, &r.Position)
	return r, true, postgres.PgxErrorToHTTPError(err)
}

// Gaps returns the user's library games whose Wikidata lookup found no item,
// no series, or a series without a position. Games not yet looked up are
// skipped.
func (repo *WikidataRepository) Gaps(
	ctx context.Context,
	userID string,
) ([]models.WikidataGap, error) {
	rows, err := repo.db.Query(ctx, `
		SELECT g.id, g.name, w.wikidata_qid, w.series_qid, w.series_label,
			CASE
				WHEN w.wikidata_qid = '' THEN 'no_item'
				WHEN w.series_qid = '' THEN 'no_series'
				ELSE 'no_position'
			END
		FROM games.steam_games g
		JOIN games.wikidata_series w ON w.steam_app_id = g.id
		WHERE g.user_id = $1
			AND (w.wikidata_qid = '' OR w.series_qid = '' OR w.position = '')
		ORDER BY g.name, g.id
	`, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	gaps := []models.WikidataGap{}
	for rows.Next() {
		var g models.WikidataGap
		if err = rows.Scan(
			&g.GameID, &g.Name, &g.QID, &g.SeriesQID, &g.SeriesLabel, &g.Gap,
		); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		gaps = append(gaps, g)
	}
	return gaps, postgres.PgxErrorToHTTPError(rows.Err())
}
