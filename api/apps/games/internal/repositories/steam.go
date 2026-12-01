package repositories

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/games/internal/models"
	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/kit/database/postgres"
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

// queryGames runs a games query with the shared column projection.
func (repo *SteamRepository) queryGames(
	ctx context.Context,
	query string,
	args ...any,
) ([]models.Game, error) {
	rows, err := repo.db.Query(ctx, query, args...)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	games := []models.Game{}
	for rows.Next() {
		var game models.Game

		err = rows.Scan(
			&game.ID,
			&game.Name,
			&game.IsDelisted,
			&game.InCompletionAverage,
			&game.CompletionRate,
			&game.Contribution,
			&game.Playtime,
			&game.ImageURL,
			&game.SmallCapsuleURL,
			&game.HeaderURL,
			&game.LastSyncedAt,
			&game.Favourite,
			&game.CoOp,
			&game.LastPlayed,
		)
		if err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}

		games = append(games, game)
	}

	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	return games, nil
}

// GetAllGames returns every stored game, delisted included: buildGamesMap
// diffs it against Steam's owned list to detect delisting. Averages want
// GetAveragedGames.
func (repo *SteamRepository) GetAllGames(
	ctx context.Context,
	userID string,
) ([]models.Game, error) {
	query := `
		SELECT id, name, is_delisted, in_completion_average, completion_rate,
		       contribution, playtime_forever, image_url, small_capsule_url,
		       header_url, last_synced_at, favourite, co_op, last_played
		FROM games.steam_games
		WHERE user_id = $1
	`

	return repo.queryGames(ctx, query, userID)
}

// GetAveragedGames returns the games in the library-wide averages; the
// distribution chart and headline rate must both use it
// (docs/adr-0018-completion-average-population.md). mode nil-matches every
// game, otherwise it keeps only games whose co_op flag agrees.
func (repo *SteamRepository) GetAveragedGames(
	ctx context.Context,
	userID string,
	mode models.PlayMode,
) ([]models.Game, error) {
	query := `
		SELECT id, name, is_delisted, in_completion_average, completion_rate,
		       contribution, playtime_forever, image_url, small_capsule_url,
		       header_url, last_synced_at, favourite, co_op, last_played
		FROM games.steam_games
		WHERE user_id = $1
		    AND in_completion_average = true
		    AND ($2::boolean IS NULL OR co_op = $2)
	`

	return repo.queryGames(ctx, query, userID, mode.CoOpFilter())
}

// GetAveragedGamesWithAchievements is GetAveragedGames limited to games that
// have achievements, so not-started ones count as 0% in the real rate.
func (repo *SteamRepository) GetAveragedGamesWithAchievements(
	ctx context.Context,
	userID string,
) ([]models.Game, error) {
	query := `
		SELECT sg.id, sg.name, sg.is_delisted, sg.in_completion_average,
		       sg.completion_rate, sg.contribution, sg.playtime_forever,
		       sg.image_url, sg.small_capsule_url, sg.header_url,
		       sg.last_synced_at, sg.favourite, sg.co_op, sg.last_played
		FROM games.steam_games sg
		WHERE sg.user_id = $1
		    AND sg.in_completion_average = true
		    AND EXISTS (
		        SELECT 1 FROM games.steam_achievements sa
		        WHERE sa.game_id = sg.id AND sa.user_id = $1
		    )
	`

	return repo.queryGames(ctx, query, userID)
}

// GetDelisted returns games missing from Steam's owned list. They're absent
// from the backlog lists yet mostly still averaged, so this is the one read
// that surfaces them.
func (repo *SteamRepository) GetDelisted(
	ctx context.Context,
	userID string,
) ([]models.Game, error) {
	query := `
		SELECT id, name, is_delisted, in_completion_average, completion_rate,
		       contribution, playtime_forever, image_url, small_capsule_url,
		       header_url, last_synced_at, favourite, co_op, last_played
		FROM games.steam_games
		WHERE user_id = $1
		    AND is_delisted = true
		ORDER BY name
	`

	return repo.queryGames(ctx, query, userID)
}

func (repo *SteamRepository) GetBacklog(
	ctx context.Context,
	userID string,
) ([]models.Game, error) {
	query := `
		SELECT sg.id, sg.name, sg.is_delisted, sg.in_completion_average,
		       sg.completion_rate, sg.contribution, sg.playtime_forever,
		       sg.image_url, sg.small_capsule_url, sg.header_url,
		       sg.last_synced_at, sg.favourite, sg.co_op, sg.last_played
		FROM games.steam_games sg
		WHERE sg.user_id = $1
		    AND CAST(sg.completion_rate AS FLOAT) = 0
		    AND sg.is_delisted = false
		    AND EXISTS (
		        SELECT 1 FROM games.steam_achievements sa
		        WHERE sa.game_id = sg.id AND sa.user_id = $1
		    )
		ORDER BY sg.name
	`

	return repo.queryGames(ctx, query, userID)
}

func (repo *SteamRepository) GetInProgress(
	ctx context.Context,
	userID string,
) ([]models.Game, error) {
	query := `
		SELECT sg.id, sg.name, sg.is_delisted, sg.in_completion_average,
		       sg.completion_rate, sg.contribution, sg.playtime_forever,
		       sg.image_url, sg.small_capsule_url, sg.header_url,
		       sg.last_synced_at, sg.favourite, sg.co_op, sg.last_played
		FROM games.steam_games sg
		WHERE sg.user_id = $1
		    AND CAST(sg.completion_rate AS FLOAT) > 0
		    AND sg.is_delisted = false
		    AND CAST(sg.completion_rate AS FLOAT) < 100
		    AND EXISTS (
		        SELECT 1 FROM games.steam_achievements sa
		        WHERE sa.game_id = sg.id AND sa.user_id = $1
		    )
		ORDER BY CAST(sg.completion_rate AS FLOAT) ASC, sg.name
	`

	return repo.queryGames(ctx, query, userID)
}

func (repo *SteamRepository) GetCompleted(
	ctx context.Context,
	userID string,
) ([]models.Game, error) {
	query := `
		SELECT sg.id, sg.name, sg.is_delisted, sg.in_completion_average,
		       sg.completion_rate, sg.contribution, sg.playtime_forever,
		       sg.image_url, sg.small_capsule_url, sg.header_url,
		       sg.last_synced_at, sg.favourite, sg.co_op, sg.last_played
		FROM games.steam_games sg
		WHERE sg.user_id = $1
		    AND sg.is_delisted = false
		    AND CAST(sg.completion_rate AS FLOAT) >= 100
		    AND EXISTS (
		        SELECT 1 FROM games.steam_achievements sa
		        WHERE sa.game_id = sg.id AND sa.user_id = $1
		    )
		ORDER BY CAST(sg.completion_rate AS FLOAT) ASC, sg.name
	`

	return repo.queryGames(ctx, query, userID)
}

// GetRecentlyActiveGames returns up to limit played games, most recent first.
func (repo *SteamRepository) GetRecentlyActiveGames(
	ctx context.Context,
	userID string,
	limit int,
) ([]models.RecentGame, error) {
	query := `
		SELECT id, name, completion_rate, image_url, small_capsule_url,
		       header_url, playtime_forever, last_played
		FROM games.steam_games
		WHERE user_id = $1
		    AND last_played IS NOT NULL
		    AND is_delisted = false
		ORDER BY last_played DESC
		LIMIT $2
	`

	rows, err := repo.db.Query(ctx, query, userID, limit)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	games := []models.RecentGame{}
	for rows.Next() {
		var game models.RecentGame

		err = rows.Scan(
			&game.ID,
			&game.Name,
			&game.CompletionRate,
			&game.ImageURL,
			&game.SmallCapsuleURL,
			&game.HeaderURL,
			&game.Playtime,
			&game.LastPlayed,
		)
		if err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}

		games = append(games, game)
	}

	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	return games, nil
}

func (repo *SteamRepository) UpsertGames(
	ctx context.Context,
	q Querier,
	games map[int]*models.Game,
	userID string,
) error {
	if q == nil {
		q = repo.db
	}

	// favourite and co_op are absent from both column lists: user-set state
	// that must survive every sync.
	query := `
		INSERT INTO games.steam_games
		    (id, user_id, name, is_delisted, in_completion_average,
		     completion_rate, contribution, playtime_forever, image_url,
		     small_capsule_url, header_url, last_synced_at, last_played)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, now(), $12)
		ON CONFLICT (id, user_id)
		DO UPDATE SET name = $3, is_delisted = $4, in_completion_average = $5,
		              completion_rate = $6, contribution = $7,
		              playtime_forever = $8, image_url = $9,
		              small_capsule_url = $10, header_url = $11,
		              last_synced_at = now(), last_played = $12
	`

	//nolint:exhaustruct //fields are optional
	b := &pgx.Batch{}
	for _, game := range games {
		b.Queue(
			query,
			game.ID,
			userID,
			game.Name,
			game.IsDelisted,
			game.InCompletionAverage,
			game.CompletionRate,
			game.Contribution,
			game.Playtime,
			game.ImageURL,
			game.SmallCapsuleURL,
			game.HeaderURL,
			game.LastPlayed,
		)
	}

	err := q.SendBatch(ctx, b).Close()
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}

	return nil
}

// SetFavourite flips a game's favourite flag. Returns
// database.ErrResourceNotFound when the game is not in the user's library.
func (repo *SteamRepository) SetFavourite(
	ctx context.Context,
	userID string,
	gameID int,
	favourite bool,
) error {
	tag, err := repo.db.Exec(ctx, `
		UPDATE games.steam_games
		SET favourite = $3
		WHERE id = $1 AND user_id = $2
	`, gameID, userID, favourite)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if tag.RowsAffected() == 0 {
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
	tag, err := repo.db.Exec(ctx, `
		UPDATE games.steam_games
		SET co_op = $3
		WHERE id = $1 AND user_id = $2
	`, gameID, userID, coOp)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if tag.RowsAffected() == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// GetLastSyncedAt returns the latest sync time, or nil when never synced.
func (repo *SteamRepository) GetLastSyncedAt(
	ctx context.Context,
	userID string,
) (*time.Time, error) {
	var lastSynced *time.Time
	err := repo.db.QueryRow(ctx, `
		SELECT max(last_synced_at) FROM games.steam_games WHERE user_id = $1
	`, userID).Scan(&lastSynced)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return lastSynced, nil
}

func (repo *SteamRepository) GetAchievementsForGames(
	ctx context.Context,
	gameIDs []int,
	userID string,
) (map[int][]models.Achievement, error) {
	query := `
		SELECT game_id, name, display_name, description, icon_url,
		       achieved, unlock_time, global_percent
		FROM games.steam_achievements
		WHERE game_id = ANY($1) AND user_id = $2
	`

	rows, err := repo.db.Query(ctx, query, gameIDs, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	achievements := map[int][]models.Achievement{}
	for rows.Next() {
		//nolint:exhaustruct //other fields are defined later
		achievement := models.Achievement{}

		err = rows.Scan(
			&achievement.GameID,
			&achievement.Name,
			&achievement.DisplayName,
			&achievement.Description,
			&achievement.IconURL,
			&achievement.Achieved,
			&achievement.UnlockTime,
			&achievement.GlobalPercent,
		)
		if err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}

		achievements[achievement.GameID] = append(
			achievements[achievement.GameID],
			achievement,
		)
	}

	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	return achievements, nil
}

func (repo *SteamRepository) GetGameByID(
	ctx context.Context,
	gameID int,
	userID string,
) (*models.Game, error) {
	query := `
		SELECT id, name, is_delisted, in_completion_average, completion_rate,
		       contribution, playtime_forever, image_url, small_capsule_url,
		       header_url, last_synced_at, favourite, co_op, last_played
		FROM games.steam_games
		WHERE id = $1 AND user_id = $2
	`

	var game models.Game
	err := repo.db.QueryRow(ctx, query, gameID, userID).Scan(
		&game.ID,
		&game.Name,
		&game.IsDelisted,
		&game.InCompletionAverage,
		&game.CompletionRate,
		&game.Contribution,
		&game.Playtime,
		&game.ImageURL,
		&game.SmallCapsuleURL,
		&game.HeaderURL,
		&game.LastSyncedAt,
		&game.Favourite,
		&game.CoOp,
		&game.LastPlayed,
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	return &game, nil
}

// ReplaceAchievements replaces a game's stored achievements on the given
// Querier (a transaction, or nil for the repository connection).
func (repo *SteamRepository) ReplaceAchievements(
	ctx context.Context,
	q Querier,
	userID string,
	gameID int,
	achievements []models.Achievement,
) error {
	if q == nil {
		q = repo.db
	}

	_, err := q.Exec(
		ctx,
		"DELETE FROM games.steam_achievements WHERE game_id = $1 AND user_id = $2",
		gameID,
		userID,
	)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}

	query := `
		INSERT INTO games.steam_achievements
		    (name, display_name, description, icon_url, user_id, game_id,
		     achieved, unlock_time, global_percent)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (name, user_id, game_id)
		DO UPDATE SET display_name = $2, description = $3, icon_url = $4,
		              achieved = $7, unlock_time = $8, global_percent = $9
	`

	//nolint:exhaustruct //fields are optional
	b := &pgx.Batch{}
	for _, achievement := range achievements {
		b.Queue(
			query,
			achievement.Name,
			achievement.DisplayName,
			achievement.Description,
			achievement.IconURL,
			userID,
			gameID,
			achievement.Achieved,
			achievement.UnlockTime,
			achievement.GlobalPercent,
		)
	}

	if err = q.SendBatch(ctx, b).Close(); err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}

	return nil
}
