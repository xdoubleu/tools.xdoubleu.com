package postgres

import (
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/outbound/postgres/sqlc"
)

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func timestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{} //nolint:exhaustruct //invalid timestamp
	}
	return pgtype.Timestamptz{Time: *t, Valid: true} //nolint:exhaustruct //no infinity
}

func float64Ptr(n pgtype.Numeric) *float64 {
	if !n.Valid {
		return nil
	}
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	return &f.Float64
}

func numeric(v *float64) pgtype.Numeric {
	if v == nil {
		return pgtype.Numeric{} //nolint:exhaustruct //invalid numeric
	}
	var n pgtype.Numeric
	_ = n.Scan(strconv.FormatFloat(*v, 'f', -1, 64))
	return n
}

func gameFromRow(r sqlc.GetAllGamesRow) domain.Game {
	return domain.Game{
		ID:                  int(r.ID),
		Name:                r.Name,
		IsDelisted:          r.IsDelisted,
		InCompletionAverage: r.InCompletionAverage,
		CompletionRate:      r.CompletionRate,
		Contribution:        r.Contribution,
		Playtime:            int(r.PlaytimeForever),
		ImageURL:            r.ImageUrl,
		SmallCapsuleURL:     r.SmallCapsuleUrl,
		HeaderURL:           r.HeaderUrl,
		LastSyncedAt:        r.LastSyncedAt.Time,
		Favourite:           r.Favourite,
		CoOp:                r.CoOp,
		LastPlayed:          timePtr(r.LastPlayed),
	}
}

func gamesFromRows[T any](
	rows []T, toRow func(T) sqlc.GetAllGamesRow,
) []domain.Game {
	games := make([]domain.Game, 0, len(rows))
	for _, row := range rows {
		games = append(games, gameFromRow(toRow(row)))
	}
	return games
}

func toAllGamesRow(r sqlc.GetAllGamesRow) sqlc.GetAllGamesRow { return r }

func toAveragedGamesRow(r sqlc.GetAveragedGamesRow) sqlc.GetAllGamesRow {
	return sqlc.GetAllGamesRow(r)
}

func toAveragedAchievementsRow(
	r sqlc.GetAveragedGamesWithAchievementsRow,
) sqlc.GetAllGamesRow {
	return sqlc.GetAllGamesRow(r)
}

func toDelistedRow(r sqlc.GetDelistedRow) sqlc.GetAllGamesRow {
	return sqlc.GetAllGamesRow(r)
}

func toBacklogRow(r sqlc.GetBacklogRow) sqlc.GetAllGamesRow {
	return sqlc.GetAllGamesRow(r)
}

func toInProgressRow(r sqlc.GetInProgressRow) sqlc.GetAllGamesRow {
	return sqlc.GetAllGamesRow(r)
}

func toCompletedRow(r sqlc.GetCompletedRow) sqlc.GetAllGamesRow {
	return sqlc.GetAllGamesRow(r)
}
