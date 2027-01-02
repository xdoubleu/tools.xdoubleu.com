package postgres

import (
	"context"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// GetSeriesGames returns userID's listed games that belong to a Wikidata
// series, with their series and position.
func (repo *SteamRepository) GetSeriesGames(
	ctx context.Context,
	userID string,
) ([]domain.SeriesGame, error) {
	rows, err := sqlc.New(repo.db).GetSeriesGames(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	games := make([]domain.SeriesGame, 0, len(rows))
	for _, row := range rows {
		games = append(games, domain.SeriesGame{
			Game: gameFromRow(sqlc.GetAllGamesRow{
				ID:                  row.ID,
				Name:                row.Name,
				IsDelisted:          row.IsDelisted,
				InCompletionAverage: row.InCompletionAverage,
				CompletionRate:      row.CompletionRate,
				Contribution:        row.Contribution,
				PlaytimeForever:     row.PlaytimeForever,
				ImageUrl:            row.ImageUrl,
				SmallCapsuleUrl:     row.SmallCapsuleUrl,
				HeaderUrl:           row.HeaderUrl,
				LastSyncedAt:        row.LastSyncedAt,
				Favourite:           row.Favourite,
				CoOp:                row.CoOp,
				LastPlayed:          row.LastPlayed,
			}),
			SeriesQID:   row.SeriesQid,
			SeriesLabel: row.SeriesLabel,
			Position:    row.Position,
		})
	}
	return games, nil
}
