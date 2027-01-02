package games_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/gamestest"
	"tools.xdoubleu.com/apps/games/api/internal/outbound/steam/steamtest"
	"tools.xdoubleu.com/apps/games/api/internal/services"
	"tools.xdoubleu.com/common/api/clients/connections"
	"tools.xdoubleu.com/common/api/kit/database"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
)

// syncFakeClient is a Steam client for SyncUser tests that can fail
// GetSchemaForGame for chosen app IDs.
type syncFakeClient struct {
	games     []services.SteamGame
	playerAch map[int][]services.SteamAchievement
	schemaErr map[int]bool
}

func (c syncFakeClient) GetOwnedGames(
	_ context.Context,
	_ string,
) (*services.OwnedGamesResponse, error) {
	return &services.OwnedGamesResponse{
		Response: services.OwnedGamesResponseData{
			GameCount: len(c.games),
			Games:     c.games,
		},
	}, nil
}

func (c syncFakeClient) GetPlayerAchievements(
	_ context.Context,
	steamID string,
	appID int,
) (*services.AchievementsResponse, error) {
	return &services.AchievementsResponse{
		PlayerStats: services.PlayerStats{
			Success:      true,
			SteamID:      steamID,
			GameName:     "",
			Achievements: c.playerAch[appID],
		},
	}, nil
}

func (c syncFakeClient) GetSchemaForGame(
	_ context.Context,
	appID int,
) (*services.GetSchemaForGameResponse, error) {
	if c.schemaErr[appID] {
		return nil, errors.New("schema unavailable")
	}
	//nolint:exhaustruct //empty schema is enough; completion uses player counts
	return &services.GetSchemaForGameResponse{}, nil
}

func (c syncFakeClient) GetGlobalAchievementPercentagesForApp(
	_ context.Context,
	_ int,
) (*services.GlobalAchievementPercentagesResponse, error) {
	//nolint:exhaustruct //anonymous inner struct initialised via field assignment
	resp := services.GlobalAchievementPercentagesResponse{}
	resp.AchievementPercentages.Achievements = []services.GlobalAchievementPercent{}
	return &resp, nil
}

func newSyncTestApp(
	t *testing.T,
	userID string,
	client services.SteamClient,
) *games.Games {
	t.Helper()
	ctx := context.Background()

	app := games.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		testApp.Logger,
		testCfg,
		testDB,
		func(_ string) services.SteamClient { return client },
		gamestest.SteamAccounts{Names: nil, Err: nil},
	)

	t.Cleanup(func() {
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.steam_achievements WHERE user_id = $1`, userID)
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.steam_games WHERE user_id = $1`, userID)
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.progress WHERE user_id = $1`, userID)
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.user_integrations WHERE user_id = $1`, userID)
	})

	return app
}

func ach(apiName string, achieved int) services.SteamAchievement {
	return services.SteamAchievement{
		APIName:     apiName,
		Achieved:    achieved,
		UnlockTime:  1700000000,
		Name:        apiName,
		Description: "",
	}
}

// TestSyncUser_SchemaFailurePreservesPriorCompletion: a game whose schema
// fetch fails keeps its prior completion_rate while the others refresh.
func TestSyncUser_SchemaFailurePreservesPriorCompletion(t *testing.T) {
	ctx := context.Background()
	const user = "sync-preserve-user"
	const gameA = 5001 // refreshed successfully on both runs
	const gameB = 5002 // schema fetch fails on the second run

	games := []services.SteamGame{
		//nolint:exhaustruct //only required fields
		{
			AppID:                    gameA,
			Name:                     "Game A",
			HasCommunityVisibleStats: true,
		},
		//nolint:exhaustruct //only required fields
		{
			AppID:                    gameB,
			Name:                     "Game B",
			HasCommunityVisibleStats: true,
		},
	}
	playerAch := map[int][]services.SteamAchievement{
		gameA: {ach("A1", 1), ach("A2", 0)}, // 1/2 => 50.00
		gameB: {ach("B1", 1), ach("B2", 1)}, // 2/2 => 100.00
	}

	app := newSyncTestApp(t, user, syncFakeClient{
		games:     games,
		playerAch: playerAch,
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app.TestSeeds().Services.Steam.SyncUser(ctx, user))

	gA, err := app.TestSeeds().Services.Steam.GetGameByID(ctx, gameA, user)
	require.NoError(t, err)
	assert.Equal(t, "50.00", gA.CompletionRate)
	assert.Equal(
		t,
		services.CapsuleURL(games[0].AppID),
		gA.ImageURL,
		"game image url is the persisted store capsule",
	)
	gB, err := app.TestSeeds().Services.Steam.GetGameByID(ctx, gameB, user)
	require.NoError(t, err)
	assert.Equal(t, "100.00", gB.CompletionRate)

	// Second run: schema fetch fails for game B only.
	app2 := newSyncTestApp(t, user, syncFakeClient{
		games:     games,
		playerAch: playerAch,
		schemaErr: map[int]bool{gameB: true},
	})
	require.NoError(t, app2.TestSeeds().Services.Steam.SyncUser(ctx, user))

	gA, err = app2.TestSeeds().Services.Steam.GetGameByID(ctx, gameA, user)
	require.NoError(t, err)
	assert.Equal(
		t,
		"50.00",
		gA.CompletionRate,
		"successfully fetched game stays correct",
	)

	gB, err = app2.TestSeeds().Services.Steam.GetGameByID(ctx, gameB, user)
	require.NoError(t, err)
	assert.Equal(t, "100.00", gB.CompletionRate,
		"game whose fetch failed keeps its prior completion rate, not 0.00")
}

// TestSyncUser_NoLongerOwnedGameIsDelisted: a dropped game is kept, delisted.
func TestSyncUser_NoLongerOwnedGameIsDelisted(t *testing.T) {
	ctx := context.Background()
	const user = "sync-delist-user"
	const keptGame = 7001
	const droppedGame = 7002

	bothGames := []services.SteamGame{
		//nolint:exhaustruct //only required fields
		{AppID: keptGame, Name: "Kept", HasCommunityVisibleStats: true},
		//nolint:exhaustruct //only required fields
		{AppID: droppedGame, Name: "Dropped", HasCommunityVisibleStats: true},
	}
	playerAch := map[int][]services.SteamAchievement{
		keptGame:    {ach("K1", 1), ach("K2", 0)},
		droppedGame: {ach("D1", 1), ach("D2", 1)},
	}

	app := newSyncTestApp(t, user, syncFakeClient{
		games:     bothGames,
		playerAch: playerAch,
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app.TestSeeds().Services.Steam.SyncUser(ctx, user))

	// Re-sync with the dropped game no longer owned.
	app2 := newSyncTestApp(t, user, syncFakeClient{
		games:     bothGames[:1],
		playerAch: playerAch,
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app2.TestSeeds().Services.Steam.SyncUser(ctx, user))

	dropped, err := app2.TestSeeds().Services.Steam.GetGameByID(ctx, droppedGame, user)
	require.NoError(t, err)
	assert.True(t, dropped.IsDelisted, "no-longer-owned game is marked delisted")
	assert.Equal(t, "100.00", dropped.CompletionRate, "delisted game keeps its rate")
}

// TestSyncUser_RefreshUpdatesListsAndRate: a refresh updates lists and rate.
func TestSyncUser_RefreshUpdatesListsAndRate(t *testing.T) {
	ctx := context.Background()
	const user = "sync-refresh-user"
	const gameA = 8001

	games := []services.SteamGame{
		//nolint:exhaustruct //only required fields
		{AppID: gameA, Name: "Game A", HasCommunityVisibleStats: true},
	}

	// First sync: 1 of 4 achieved => 25.00
	app := newSyncTestApp(t, user, syncFakeClient{
		games: games,
		playerAch: map[int][]services.SteamAchievement{
			gameA: {ach("A1", 1), ach("A2", 0), ach("A3", 0), ach("A4", 0)},
		},
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app.TestSeeds().Services.Steam.SyncUser(ctx, user))

	inProgress, err := app.TestSeeds().Services.Steam.GetInProgress(ctx, user)
	require.NoError(t, err)
	require.Len(t, inProgress, 1)
	assert.Equal(t, "25.00", inProgress[0].CompletionRate)

	rate, err := app.TestSeeds().Services.Progress.GetCurrentSteamCompletionRate(
		ctx,
		user,
	)
	require.NoError(t, err)
	assert.Equal(t, "25.00", rate)

	// Refresh: 2 of 4 achieved => 50.00
	app2 := newSyncTestApp(t, user, syncFakeClient{
		games: games,
		playerAch: map[int][]services.SteamAchievement{
			gameA: {ach("A1", 1), ach("A2", 1), ach("A3", 0), ach("A4", 0)},
		},
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app2.TestSeeds().Services.Steam.SyncUser(ctx, user))

	inProgress, err = app2.TestSeeds().Services.Steam.GetInProgress(ctx, user)
	require.NoError(t, err)
	require.Len(t, inProgress, 1)
	assert.Equal(t, "50.00", inProgress[0].CompletionRate,
		"refreshed game must show the updated completion rate")

	rate, err = app2.TestSeeds().Services.Progress.GetCurrentSteamCompletionRate(
		ctx,
		user,
	)
	require.NoError(t, err)
	assert.Equal(t, "50.00", rate,
		"dashboard current rate must reflect the refreshed achievements")
}

// TestSyncUser_RatePreservedOnPartialFetchFailure: the rate still covers a
// game whose fetch failed, using its persisted achievements.
func TestSyncUser_RatePreservedOnPartialFetchFailure(t *testing.T) {
	ctx := context.Background()
	const user = "sync-rate-partial-user"
	const gameA = 8101 // 1/4 => 25.00, always succeeds
	const gameB = 8102 // 4/4 => 100.00, fails on the refresh

	games := []services.SteamGame{
		//nolint:exhaustruct //only required fields
		{AppID: gameA, Name: "Game A", HasCommunityVisibleStats: true},
		//nolint:exhaustruct //only required fields
		{AppID: gameB, Name: "Game B", HasCommunityVisibleStats: true},
	}
	playerAch := map[int][]services.SteamAchievement{
		gameA: {ach("A1", 1), ach("A2", 0), ach("A3", 0), ach("A4", 0)},
		gameB: {ach("B1", 1), ach("B2", 1), ach("B3", 1), ach("B4", 1)},
	}

	// First sync: both succeed. Rate = avg(25, 100) = 62.50.
	app := newSyncTestApp(t, user, syncFakeClient{
		games: games, playerAch: playerAch, schemaErr: map[int]bool{},
	})
	require.NoError(t, app.TestSeeds().Services.Steam.SyncUser(ctx, user))

	rate, err := app.TestSeeds().Services.Progress.GetCurrentSteamCompletionRate(
		ctx,
		user,
	)
	require.NoError(t, err)
	require.Equal(t, "62.50", rate)

	// Game B's fetch fails; its achievements are preserved, so rate stays 62.50.
	app2 := newSyncTestApp(t, user, syncFakeClient{
		games: games, playerAch: playerAch, schemaErr: map[int]bool{gameB: true},
	})
	require.NoError(t, app2.TestSeeds().Services.Steam.SyncUser(ctx, user))

	rate, err = app2.TestSeeds().Services.Progress.GetCurrentSteamCompletionRate(
		ctx,
		user,
	)
	require.NoError(t, err)
	assert.Equal(t, "62.50", rate,
		"current rate must include the game whose fetch failed (kept from DB)")
}

// TestSyncUser_RefetchesGameMetadata: name/playtime refresh on every sync.
func TestSyncUser_RefetchesGameMetadata(t *testing.T) {
	ctx := context.Background()
	const user = "sync-metadata-user"
	const gameID = 8201

	playerAch := map[int][]services.SteamAchievement{
		gameID: {ach("M1", 1), ach("M2", 0)},
	}

	app := newSyncTestApp(t, user, syncFakeClient{
		games: []services.SteamGame{
			//nolint:exhaustruct //only required fields
			{AppID: gameID, Name: "Old Name", PlaytimeForever: 60,
				HasCommunityVisibleStats: true},
		},
		playerAch: playerAch,
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app.TestSeeds().Services.Steam.SyncUser(ctx, user))

	// Refresh: Steam now reports a new name and more playtime.
	app2 := newSyncTestApp(t, user, syncFakeClient{
		games: []services.SteamGame{
			//nolint:exhaustruct //only required fields
			{AppID: gameID, Name: "New Name", PlaytimeForever: 600,
				HasCommunityVisibleStats: true},
		},
		playerAch: playerAch,
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app2.TestSeeds().Services.Steam.SyncUser(ctx, user))

	game, err := app2.TestSeeds().Services.Steam.GetGameByID(ctx, gameID, user)
	require.NoError(t, err)
	assert.Equal(t, "New Name", game.Name, "game name must be refetched")
	assert.Equal(t, 600, game.Playtime, "game playtime must be refetched")
}

// TestSteamWithTx_CommitAndRollback: nil commits, an error rolls back.
func TestSteamWithTx_CommitAndRollback(t *testing.T) {
	ctx := context.Background()
	repo := testApp.TestSeeds().Repositories.Steam
	const user = "withtx-user"
	const committedID = 6001
	const rolledBackID = 6002

	t.Cleanup(func() {
		_, _ = testDB.Exec(ctx,
			`DELETE FROM games.steam_games WHERE user_id = $1`, user)
	})

	game := func(id int) map[int]*domain.Game {
		return map[int]*domain.Game{
			id: {
				ID: id, Name: "tx game", IsDelisted: false,
				CompletionRate: "0.00", Contribution: "0.0000", Playtime: 0,
			},
		}
	}

	err := repo.WithTx(ctx, func(tx pgx.Tx) error {
		return repo.UpsertGames(ctx, tx, game(committedID), user)
	})
	require.NoError(t, err)

	stored, err := repo.GetGameByID(ctx, committedID, user)
	require.NoError(t, err)
	assert.Equal(t, committedID, stored.ID)

	// Rollback path: write a row, then return an error from the callback.
	sentinel := errors.New("boom")
	err = repo.WithTx(ctx, func(tx pgx.Tx) error {
		if errIn := repo.UpsertGames(ctx, tx, game(rolledBackID), user); errIn != nil {
			return errIn
		}
		return sentinel
	})
	require.ErrorIs(t, err, sentinel)

	_, err = repo.GetGameByID(ctx, rolledBackID, user)
	require.Error(t, err, "rolled-back game must not be persisted")
}

// TestSyncGame_UpdatesAchievements: SyncGame refreshes one game only.
func TestSyncGame_UpdatesAchievements(t *testing.T) {
	ctx := context.Background()
	const user = "syncgame-update-user"
	const gameID = 9001

	game := services.SteamGame{ //nolint:exhaustruct //only required fields
		AppID: gameID, Name: "SyncGame Test", HasCommunityVisibleStats: true,
	}

	// Seed: 1/4 achieved => 25.00
	app1 := newSyncTestApp(t, user, syncFakeClient{
		games: []services.SteamGame{game},
		playerAch: map[int][]services.SteamAchievement{
			gameID: {ach("G1", 1), ach("G2", 0), ach("G3", 0), ach("G4", 0)},
		},
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app1.TestSeeds().Services.Steam.SyncUser(ctx, user))

	g, err := app1.TestSeeds().Services.Steam.GetGameByID(ctx, gameID, user)
	require.NoError(t, err)
	assert.Equal(t, "25.00", g.CompletionRate)

	// SyncGame: 2/4 achieved => 50.00
	app2 := newSyncTestApp(t, user, syncFakeClient{
		games: []services.SteamGame{game},
		playerAch: map[int][]services.SteamAchievement{
			gameID: {ach("G1", 1), ach("G2", 1), ach("G3", 0), ach("G4", 0)},
		},
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app2.TestSeeds().Services.Steam.SyncGame(ctx, user, gameID))

	g, err = app2.TestSeeds().Services.Steam.GetGameByID(ctx, gameID, user)
	require.NoError(t, err)
	assert.Equal(t, "50.00", g.CompletionRate,
		"SyncGame must update the game's completion rate")
}

// TestSyncGame_UpdatesTotalCompletionRate: SyncGame also recomputes the
// library-wide progress graph.
func TestSyncGame_UpdatesTotalCompletionRate(t *testing.T) {
	ctx := context.Background()
	const user = "syncgame-total-rate-user"
	const gameA = 9101 // refetched via SyncGame
	const gameB = 9102 // untouched; must keep contributing its stored rate

	gameADef := services.SteamGame{ //nolint:exhaustruct //only required fields
		AppID: gameA, Name: "Game A", HasCommunityVisibleStats: true,
	}
	gameBDef := services.SteamGame{ //nolint:exhaustruct //only required fields
		AppID: gameB, Name: "Game B", HasCommunityVisibleStats: true,
	}

	// Seed both games: A 1/4 => 25.00, B 4/4 => 100.00. avg => 62.50.
	app := newSyncTestApp(t, user, syncFakeClient{
		games: []services.SteamGame{gameADef, gameBDef},
		playerAch: map[int][]services.SteamAchievement{
			gameA: {ach("A1", 1), ach("A2", 0), ach("A3", 0), ach("A4", 0)},
			gameB: {ach("B1", 1), ach("B2", 1), ach("B3", 1), ach("B4", 1)},
		},
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app.TestSeeds().Services.Steam.SyncUser(ctx, user))

	rate, err := app.TestSeeds().Services.Progress.GetCurrentSteamCompletionRate(
		ctx,
		user,
	)
	require.NoError(t, err)
	require.Equal(t, "62.50", rate)

	// SyncGame only game A: 2/4 => 50.00. New avg with B still at 100 => 75.00.
	app2 := newSyncTestApp(t, user, syncFakeClient{
		games: []services.SteamGame{gameADef, gameBDef},
		playerAch: map[int][]services.SteamAchievement{
			gameA: {ach("A1", 1), ach("A2", 1), ach("A3", 0), ach("A4", 0)},
			gameB: {ach("B1", 1), ach("B2", 1), ach("B3", 1), ach("B4", 1)},
		},
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app2.TestSeeds().Services.Steam.SyncGame(ctx, user, gameA))

	rate, err = app2.TestSeeds().Services.Progress.GetCurrentSteamCompletionRate(
		ctx,
		user,
	)
	require.NoError(t, err)
	assert.Equal(t, "75.00", rate,
		"SyncGame must recompute the total rate, including other games' stored data")
}

// TestSyncGame_UnconfiguredCreds: SyncGame is a no-op without Steam creds.
func TestSyncGame_UnconfiguredCreds(t *testing.T) {
	ctx := context.Background()
	const user = "syncgame-nocreds-user"

	app := games.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(user),
		testApp.Logger,
		testCfg,
		testDB,
		func(_ string) services.SteamClient { return nil },
		gamestest.SteamAccounts{Names: nil, Err: connections.ErrNotConnected},
	)

	err := app.TestSeeds().Services.Steam.SyncGame(ctx, user, 9999)
	assert.NoError(t, err, "SyncGame with no credentials must be a no-op")
}

// TestSyncGame_FetchErrorPropagates: a fetch error is returned, data unchanged.
func TestSyncGame_FetchErrorPropagates(t *testing.T) {
	ctx := context.Background()
	const user = "syncgame-error-user"
	const gameID = 9002

	game := services.SteamGame{ //nolint:exhaustruct //only required fields
		AppID: gameID, Name: "Error Game", HasCommunityVisibleStats: true,
	}

	// Seed: 1/2 achieved => 50.00
	app1 := newSyncTestApp(t, user, syncFakeClient{
		games: []services.SteamGame{game},
		playerAch: map[int][]services.SteamAchievement{
			gameID: {ach("E1", 1), ach("E2", 0)},
		},
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app1.TestSeeds().Services.Steam.SyncUser(ctx, user))

	g, err := app1.TestSeeds().Services.Steam.GetGameByID(ctx, gameID, user)
	require.NoError(t, err)
	assert.Equal(t, "50.00", g.CompletionRate)

	// SyncGame with a schema fetch failure: must return error.
	app2 := newSyncTestApp(t, user, syncFakeClient{
		games:     []services.SteamGame{game},
		playerAch: map[int][]services.SteamAchievement{},
		schemaErr: map[int]bool{gameID: true},
	})
	err = app2.TestSeeds().Services.Steam.SyncGame(ctx, user, gameID)
	assert.Error(t, err, "SyncGame must propagate Steam fetch errors")

	g, err = app2.TestSeeds().Services.Steam.GetGameByID(ctx, gameID, user)
	require.NoError(t, err)
	assert.Equal(t, "50.00", g.CompletionRate,
		"stored data must be unchanged after a failed SyncGame")
}

// TestSyncUser_DelistedGameStillCountsWhenNothingTookItOver: a delisted game
// keeps counting.
func TestSyncUser_DelistedGameStillCountsWhenNothingTookItOver(t *testing.T) {
	ctx := context.Background()
	const user = "sync-delist-average-user"
	const liveLow = 7101
	const liveHigh = 7102
	const delisted = 7103

	allGames := []services.SteamGame{
		//nolint:exhaustruct //only required fields
		{AppID: liveLow, Name: "Live Low", HasCommunityVisibleStats: true},
		//nolint:exhaustruct //only required fields
		{AppID: liveHigh, Name: "Live High", HasCommunityVisibleStats: true},
		//nolint:exhaustruct //only required fields
		{AppID: delisted, Name: "Delisted", HasCommunityVisibleStats: true},
	}
	playerAch := map[int][]services.SteamAchievement{
		liveLow:  {ach("L1", 1), ach("L2", 0), ach("L3", 0), ach("L4", 0)},
		liveHigh: {ach("H1", 1), ach("H2", 1), ach("H3", 1), ach("H4", 0)},
		delisted: {ach("D1", 1), ach("D2", 1)},
	}

	app := newSyncTestApp(t, user, syncFakeClient{
		games:     allGames,
		playerAch: playerAch,
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app.TestSeeds().Services.Steam.SyncUser(ctx, user))

	// Re-sync with the third game no longer owned: it becomes delisted at 100%.
	app2 := newSyncTestApp(t, user, syncFakeClient{
		games:     allGames[:2],
		playerAch: playerAch,
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app2.TestSeeds().Services.Steam.SyncUser(ctx, user))

	stored, err := app2.TestSeeds().Services.Steam.GetGameByID(ctx, delisted, user)
	require.NoError(t, err)
	require.True(t, stored.IsDelisted)
	require.Equal(t, "100.00", stored.CompletionRate)
	assert.True(t, stored.InCompletionAverage,
		"no listed game carries D1/D2, so the delisted game keeps counting")

	// 25.00, 75.00 and the delisted 100.00 average to 66.66.
	rate, err := app2.TestSeeds().Services.Progress.GetCurrentSteamCompletionRate(
		ctx,
		user,
	)
	require.NoError(t, err)
	assert.Equal(t, "66.66", rate,
		"headline rate counts a delisted game nothing took over")

	counts, bucketGames, err := app2.TestSeeds().Services.Progress.
		GetCompletionRateDistribution(ctx, user, domain.PlayModeAll)
	require.NoError(t, err)
	assert.Equal(t, 1, counts[10],
		"the delisted 100 percent game occupies its distribution bucket")

	total := 0
	for _, c := range counts {
		total += c
	}
	assert.Equal(t, 3, total,
		"distribution covers the same games the headline rate averages")

	found := false
	for _, bucket := range bucketGames {
		for _, g := range bucket {
			if g.ID == delisted {
				found = true
			}
		}
	}
	assert.True(t, found, "delisted game appears in the distribution")

	// It is absent from the backlog lists, so the payload reports it apart.
	payload, err := app2.TestSeeds().Services.Library.GetSteam(
		ctx, user, time.Now().AddDate(0, 0, -7), time.Now(), domain.PlayModeAll,
	)
	require.NoError(t, err)
	require.Len(t, payload.Delisted, 1)
	assert.Equal(t, delisted, payload.Delisted[0].ID)
	for _, list := range [][]domain.Game{
		payload.NotStarted, payload.InProgress, payload.Completed,
	} {
		for _, g := range list {
			assert.NotEqual(t, delisted, g.ID,
				"delisted game stays out of the backlog lists")
		}
	}
}

// TestSyncUser_SupersededDelistedGameLeavesTheAverage: a delisted game whose
// achievements a listed game absorbed is not double-counted.
func TestSyncUser_SupersededDelistedGameLeavesTheAverage(t *testing.T) {
	ctx := context.Background()
	const user = "sync-superseded-user"
	const successor = 7301
	const episode = 7302

	allGames := []services.SteamGame{
		//nolint:exhaustruct //only required fields
		{AppID: successor, Name: "Successor", HasCommunityVisibleStats: true},
		//nolint:exhaustruct //only required fields
		{AppID: episode, Name: "Episode", HasCommunityVisibleStats: true},
	}
	// The successor's schema absorbed the episode's two achievements.
	playerAch := map[int][]services.SteamAchievement{
		successor: {ach("S1", 1), ach("S2", 1), ach("D1", 0), ach("D2", 0)},
		episode:   {ach("D1", 1), ach("D2", 1)},
	}

	app := newSyncTestApp(t, user, syncFakeClient{
		games:     allGames,
		playerAch: playerAch,
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app.TestSeeds().Services.Steam.SyncUser(ctx, user))

	app2 := newSyncTestApp(t, user, syncFakeClient{
		games:     allGames[:1],
		playerAch: playerAch,
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app2.TestSeeds().Services.Steam.SyncUser(ctx, user))

	stored, err := app2.TestSeeds().Services.Steam.GetGameByID(ctx, episode, user)
	require.NoError(t, err)
	require.True(t, stored.IsDelisted)
	assert.False(t, stored.InCompletionAverage,
		"the successor carries D1/D2, so the episode must leave the average")

	// Only the successor counts: 2 of 4 => 50.00, not 75.00.
	rate, err := app2.TestSeeds().Services.Progress.GetCurrentSteamCompletionRate(
		ctx,
		user,
	)
	require.NoError(t, err)
	assert.Equal(t, "50.00", rate,
		"a superseded game must not put its achievements in the average twice")

	counts, _, err := app2.TestSeeds().Services.Progress.
		GetCompletionRateDistribution(ctx, user, domain.PlayModeAll)
	require.NoError(t, err)
	total := 0
	for _, c := range counts {
		total += c
	}
	assert.Equal(t, 1, total, "distribution covers only the successor")
}

// TestSyncGame_DelistedGameCountsTowardTotalRate: same rule on SyncGame.
func TestSyncGame_DelistedGameCountsTowardTotalRate(t *testing.T) {
	ctx := context.Background()
	const user = "sync-game-delist-user"
	const live = 7201
	const delisted = 7202

	allGames := []services.SteamGame{
		//nolint:exhaustruct //only required fields
		{AppID: live, Name: "Live", HasCommunityVisibleStats: true},
		//nolint:exhaustruct //only required fields
		{AppID: delisted, Name: "Delisted", HasCommunityVisibleStats: true},
	}
	playerAch := map[int][]services.SteamAchievement{
		live:     {ach("L1", 1), ach("L2", 0), ach("L3", 0), ach("L4", 0)},
		delisted: {ach("D1", 1), ach("D2", 1)},
	}

	app := newSyncTestApp(t, user, syncFakeClient{
		games:     allGames,
		playerAch: playerAch,
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app.TestSeeds().Services.Steam.SyncUser(ctx, user))

	app2 := newSyncTestApp(t, user, syncFakeClient{
		games:     allGames[:1],
		playerAch: playerAch,
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app2.TestSeeds().Services.Steam.SyncUser(ctx, user))

	// Live game 2/4 => 50.00, averaged with delisted 100.00 => 75.00.
	app3 := newSyncTestApp(t, user, syncFakeClient{
		games: allGames[:1],
		playerAch: map[int][]services.SteamAchievement{
			live:     {ach("L1", 1), ach("L2", 1), ach("L3", 0), ach("L4", 0)},
			delisted: playerAch[delisted],
		},
		schemaErr: map[int]bool{},
	})
	require.NoError(t, app3.TestSeeds().Services.Steam.SyncGame(ctx, user, live))

	rate, err := app3.TestSeeds().Services.Progress.GetCurrentSteamCompletionRate(
		ctx,
		user,
	)
	require.NoError(t, err)
	assert.Equal(t, "75.00", rate,
		"single-game refresh keeps counting a delisted game in the average")
}

func (c syncFakeClient) GetArchivedAchievements(
	_ context.Context,
	_ int,
) (map[string]bool, error) {
	return map[string]bool{}, nil
}

// TestSyncGame_UnknownGameSkipsSteam: with Steam configured, an unknown game
// is not found before Steam (which rejects unknown apps) is asked.
func TestSyncGame_UnknownGameSkipsSteam(t *testing.T) {
	const unknownGame = 999999
	app := newSyncTestApp(t, "refresh-unknown-game-user", syncFakeClient{
		games:     []services.SteamGame{},
		playerAch: map[int][]services.SteamAchievement{},
		schemaErr: map[int]bool{unknownGame: true},
	})

	err := app.TestSeeds().Services.Steam.SyncGame(
		t.Context(), "refresh-unknown-game-user", unknownGame,
	)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
}

// TestFavouriteAndCoOpSurviveSync: a Steam refresh never resets user-set flags.
func TestFavouriteAndCoOpSurviveSync(t *testing.T) {
	const user = "favourite-survives-user"
	ctx := context.Background()
	app := newSyncTestApp(t, user, steamtest.NewMockSteamClient())
	svc := app.TestSeeds().Services.Steam
	require.NoError(t, svc.SyncUser(ctx, user))

	require.NoError(t, svc.SetFavourite(ctx, user, 1, true))
	require.NoError(t, svc.SetCoOp(ctx, user, 1, true))
	game, err := svc.GetGameByID(ctx, 1, user)
	require.NoError(t, err)
	assert.True(t, game.Favourite)
	assert.True(t, game.CoOp)

	require.NoError(t, svc.SyncUser(ctx, user))
	game, err = svc.GetGameByID(ctx, 1, user)
	require.NoError(t, err)
	assert.True(t, game.Favourite, "favourite must survive a Steam sync")
	assert.True(t, game.CoOp, "co-op must survive a Steam sync")
}
