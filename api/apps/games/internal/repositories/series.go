package repositories

import (
	"context"

	"tools.xdoubleu.com/apps/games/internal/models"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

// GetSeriesGames returns userID's listed games that belong to a Wikidata
// series, with their series and position.
func (repo *SteamRepository) GetSeriesGames(
	ctx context.Context,
	userID string,
) ([]models.SeriesGame, error) {
	rows, err := repo.db.Query(ctx, `
		SELECT g.id, g.name, g.is_delisted, g.in_completion_average,
		       g.completion_rate, g.contribution, g.playtime_forever,
		       g.image_url, g.small_capsule_url, g.header_url,
		       g.last_synced_at, g.favourite, g.co_op, g.last_played,
		       w.series_qid, w.series_label, w.position
		FROM games.steam_games g
		JOIN games.wikidata_series w ON w.steam_app_id = g.id
		WHERE g.user_id = $1 AND g.is_delisted = false AND w.series_qid <> ''
	`, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	games := []models.SeriesGame{}
	for rows.Next() {
		var g models.SeriesGame
		err = rows.Scan(
			&g.ID, &g.Name, &g.IsDelisted, &g.InCompletionAverage,
			&g.CompletionRate, &g.Contribution, &g.Playtime,
			&g.ImageURL, &g.SmallCapsuleURL, &g.HeaderURL,
			&g.LastSyncedAt, &g.Favourite, &g.CoOp, &g.LastPlayed,
			&g.SeriesQID, &g.SeriesLabel, &g.Position,
		)
		if err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		games = append(games, g)
	}
	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return games, nil
}
