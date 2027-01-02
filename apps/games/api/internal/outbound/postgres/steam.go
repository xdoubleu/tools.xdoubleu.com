package postgres

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

type SteamRepository struct {
	db postgres.DB
}

// WithTx runs fn in one transaction, rolling back on error.
func (repo *SteamRepository) WithTx(
	ctx context.Context,
	fn func(tx pgx.Tx) error,
) error {
	//nolint:exhaustruct //default tx options
	tx, err := repo.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if err = fn(tx); err != nil {
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}

	return nil
}

// GetAllGames returns every stored game, delisted included: buildGamesMap
// diffs it against Steam's owned list to detect delisting. Averages want
// GetAveragedGames.
func (repo *SteamRepository) GetAllGames(
	ctx context.Context,
	userID string,
) ([]domain.Game, error) {
	rows, err := sqlc.New(repo.db).GetAllGames(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return gamesFromRows(rows, toAllGamesRow), nil
}

// GetAveragedGames returns the games in the library-wide averages; the
// distribution chart and headline rate must both use it. mode nil-matches every
// game, otherwise it keeps only games whose co_op flag agrees.
func (repo *SteamRepository) GetAveragedGames(
	ctx context.Context,
	userID string,
	mode domain.PlayMode,
) ([]domain.Game, error) {
	filter := mode.CoOpFilter()
	coOp := pgtype.Bool{} //nolint:exhaustruct //null filter
	if filter != nil {
		coOp = pgtype.Bool{Bool: *filter, Valid: true}
	}
	rows, err := sqlc.New(repo.db).GetAveragedGames(
		ctx, sqlc.GetAveragedGamesParams{UserID: userID, CoOp: coOp},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return gamesFromRows(rows, toAveragedGamesRow), nil
}

// GetAveragedGamesWithAchievements is GetAveragedGames limited to games that
// have achievements, so not-started ones count as 0% in the real rate.
func (repo *SteamRepository) GetAveragedGamesWithAchievements(
	ctx context.Context,
	userID string,
) ([]domain.Game, error) {
	rows, err := sqlc.New(repo.db).GetAveragedGamesWithAchievements(
		ctx, userID,
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return gamesFromRows(rows, toAveragedAchievementsRow), nil
}

// GetDelisted returns games missing from Steam's owned list. They're absent
// from the backlog lists yet mostly still averaged, so this is the one read
// that surfaces them.
func (repo *SteamRepository) GetDelisted(
	ctx context.Context,
	userID string,
) ([]domain.Game, error) {
	rows, err := sqlc.New(repo.db).GetDelisted(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return gamesFromRows(rows, toDelistedRow), nil
}

func (repo *SteamRepository) GetBacklog(
	ctx context.Context,
	userID string,
) ([]domain.Game, error) {
	rows, err := sqlc.New(repo.db).GetBacklog(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return gamesFromRows(rows, toBacklogRow), nil
}

func (repo *SteamRepository) GetInProgress(
	ctx context.Context,
	userID string,
) ([]domain.Game, error) {
	rows, err := sqlc.New(repo.db).GetInProgress(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return gamesFromRows(rows, toInProgressRow), nil
}

func (repo *SteamRepository) GetCompleted(
	ctx context.Context,
	userID string,
) ([]domain.Game, error) {
	rows, err := sqlc.New(repo.db).GetCompleted(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return gamesFromRows(rows, toCompletedRow), nil
}

// GetRecentlyActiveGames returns up to limit played games, most recent first.
func (repo *SteamRepository) GetRecentlyActiveGames(
	ctx context.Context,
	userID string,
	limit int,
) ([]domain.RecentGame, error) {
	rows, err := sqlc.New(repo.db).GetRecentlyActiveGames(
		ctx, sqlc.GetRecentlyActiveGamesParams{
			UserID: userID,
			Limit:  int32(limit), //nolint:gosec //small page size
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	games := make([]domain.RecentGame, 0, len(rows))
	for _, row := range rows {
		games = append(games, domain.RecentGame{
			ID:              int(row.ID),
			Name:            row.Name,
			CompletionRate:  row.CompletionRate,
			ImageURL:        row.ImageUrl,
			SmallCapsuleURL: row.SmallCapsuleUrl,
			HeaderURL:       row.HeaderUrl,
			Playtime:        int(row.PlaytimeForever),
			LastPlayed:      row.LastPlayed.Time,
		})
	}

	return games, nil
}

func (repo *SteamRepository) UpsertGames(
	ctx context.Context,
	q Querier,
	games map[int]*domain.Game,
	userID string,
) error {
	if q == nil {
		q = repo.db
	}

	// favourite and co_op are absent from both column lists: user-set state
	// that must survive every sync.
	queries := sqlc.New(q)
	for _, game := range games {
		err := queries.UpsertGame(ctx, sqlc.UpsertGameParams{
			ID:                  int64(game.ID),
			UserID:              userID,
			Name:                game.Name,
			IsDelisted:          game.IsDelisted,
			InCompletionAverage: game.InCompletionAverage,
			CompletionRate:      game.CompletionRate,
			Contribution:        parseContribution(game.Contribution),
			PlaytimeForever:     int64(game.Playtime),
			ImageUrl:            game.ImageURL,
			SmallCapsuleUrl:     game.SmallCapsuleURL,
			HeaderUrl:           game.HeaderURL,
			LastPlayed:          timestamptz(game.LastPlayed),
		})
		if err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
	}

	return nil
}

func parseContribution(value string) float32 {
	f, _ := strconv.ParseFloat(value, 32)
	return float32(f)
}

// SetFavourite flips a game's favourite flag. Returns
// database.ErrResourceNotFound when the game is not in the user's library.
func (repo *SteamRepository) SetFavourite(
	ctx context.Context,
	userID string,
	gameID int,
	favourite bool,
) error {
	done, err := sqlc.New(repo.db).SetFavourite(
		ctx, sqlc.SetFavouriteParams{
			ID:        int64(gameID),
			UserID:    userID,
			Favourite: favourite,
		},
	)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// SetCoOp flips a game's co-op flag. Returns database.ErrResourceNotFound
// when the game is not in the user's library.
func (repo *SteamRepository) SetCoOp(
	ctx context.Context,
	userID string,
	gameID int,
	coOp bool,
) error {
	done, err := sqlc.New(repo.db).SetCoOp(ctx, sqlc.SetCoOpParams{
		ID:     int64(gameID),
		UserID: userID,
		CoOp:   coOp,
	})
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// GetLastSyncedAt returns the latest sync time, or nil when never synced.
func (repo *SteamRepository) GetLastSyncedAt(
	ctx context.Context,
	userID string,
) (*time.Time, error) {
	lastSynced, err := sqlc.New(repo.db).GetLastSyncedAt(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return timePtr(lastSynced), nil
}

func (repo *SteamRepository) GetAchievementsForGames(
	ctx context.Context,
	gameIDs []int,
	userID string,
) (map[int][]domain.Achievement, error) {
	ids := make([]int64, len(gameIDs))
	for i, id := range gameIDs {
		ids[i] = int64(id)
	}
	rows, err := sqlc.New(repo.db).GetAchievementsForGames(
		ctx, sqlc.GetAchievementsForGamesParams{
			Column1: ids,
			UserID:  userID,
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	achievements := map[int][]domain.Achievement{}
	for _, row := range rows {
		gameID := int(row.GameID)
		achievements[gameID] = append(
			achievements[gameID],
			domain.Achievement{
				GameID:        gameID,
				Name:          row.Name,
				DisplayName:   row.DisplayName,
				Description:   row.Description,
				IconURL:       row.IconUrl,
				Achieved:      row.Achieved,
				UnlockTime:    timePtr(row.UnlockTime),
				GlobalPercent: float64Ptr(row.GlobalPercent),
			},
		)
	}

	return achievements, nil
}

func (repo *SteamRepository) GetGameByID(
	ctx context.Context,
	gameID int,
	userID string,
) (*domain.Game, error) {
	row, err := sqlc.New(repo.db).GetGameByID(
		ctx, sqlc.GetGameByIDParams{
			ID:     int64(gameID),
			UserID: userID,
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	game := gameFromRow(sqlc.GetAllGamesRow(row))
	return &game, nil
}

// ReplaceAchievements replaces a game's stored achievements on the given
// Querier (a transaction, or nil for the repository connection).
func (repo *SteamRepository) ReplaceAchievements(
	ctx context.Context,
	q Querier,
	userID string,
	gameID int,
	achievements []domain.Achievement,
) error {
	if q == nil {
		q = repo.db
	}

	queries := sqlc.New(q)
	err := queries.DeleteAchievements(ctx, sqlc.DeleteAchievementsParams{
		GameID: int64(gameID),
		UserID: userID,
	})
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}

	for _, achievement := range achievements {
		err = queries.UpsertAchievement(ctx, sqlc.UpsertAchievementParams{
			Name:          achievement.Name,
			DisplayName:   achievement.DisplayName,
			Description:   achievement.Description,
			IconUrl:       achievement.IconURL,
			UserID:        userID,
			GameID:        int64(gameID),
			Achieved:      achievement.Achieved,
			UnlockTime:    timestamptz(achievement.UnlockTime),
			GlobalPercent: numeric(achievement.GlobalPercent),
		})
		if err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
	}

	return nil
}
