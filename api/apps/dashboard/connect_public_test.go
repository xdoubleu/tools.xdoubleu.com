package dashboard_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games"
	booksv1 "tools.xdoubleu.com/gen/books/v1"
	dashboardv1 "tools.xdoubleu.com/gen/dashboard/v1"
	"tools.xdoubleu.com/gen/dashboard/v1/dashboardv1connect"
	sharedmodels "tools.xdoubleu.com/internal/models"
	"tools.xdoubleu.com/internal/platform/account"
)

// Distinct owners per dashboard so their seeded data never collide.
const publicGamesUserID = "eeeeeeee-1111-2222-3333-444444444444"
const publicReadingUserID = "dddddddd-1111-2222-3333-444444444444"

const publicGamesToken = "test-games-dashboard-token"
const publicReadingToken = "test-reading-dashboard-token"
const publicDisplayName = "Public Dashboard Owner"

// ensureProfileShare mirrors cmd/api's global share migrations so these tests
// can run first, then links the two dashboard tokens to their owners.
func ensureProfileShare(t *testing.T) {
	t.Helper()
	ctx := context.Background()

	stmts := []string{
		"CREATE SCHEMA IF NOT EXISTS global",
		`CREATE TABLE IF NOT EXISTS global.app_users (
			id           TEXT PRIMARY KEY,
			email        TEXT NOT NULL,
			last_seen    TIMESTAMPTZ NOT NULL DEFAULT now(),
			role         TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('admin','user')),
			display_name TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS global.profile_shares (
			user_id TEXT NOT NULL,
			app TEXT NOT NULL CHECK (app IN ('reading', 'games')),
			token TEXT UNIQUE NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			PRIMARY KEY (user_id, app)
		)`,
	}
	for _, stmt := range stmts {
		_, err := testDB.Exec(ctx, stmt)
		require.NoError(t, err)
	}

	for _, userID := range []string{publicGamesUserID, publicReadingUserID} {
		_, err := testDB.Exec(ctx, `
			INSERT INTO global.app_users (id, email, display_name)
			VALUES ($1, $1 || '@example.com', $2)
			ON CONFLICT (id) DO UPDATE SET display_name = EXCLUDED.display_name
		`, userID, publicDisplayName)
		require.NoError(t, err)
	}

	repo := account.NewProfileSharesRepository(testDB)
	_, err := repo.Upsert(
		ctx,
		publicGamesUserID,
		sharedmodels.DashboardKindGames,
		publicGamesToken,
	)
	require.NoError(t, err)
	_, err = repo.Upsert(
		ctx, publicReadingUserID, sharedmodels.DashboardKindReading, publicReadingToken,
	)
	require.NoError(t, err)
}

// seedPublicSteamData inserts a minimal Steam library for publicGamesUserID
// via SQL (games' services are internal; same convention as seedPublicBook).
func seedPublicSteamData(t *testing.T) {
	t.Helper()
	ctx := context.Background()

	require.NoError(
		t,
		testGames.SaveIntegrations(ctx, publicGamesUserID, games.Integrations{
			SteamUserID: "76561197960287930",
		}),
	)

	stmts := []string{
		`INSERT INTO games.steam_games (id, user_id, name, last_played)
		 VALUES (1, $1, 'Public Test Game', now())
		 ON CONFLICT (id, user_id) DO UPDATE SET last_played = now()`,
		`INSERT INTO games.steam_achievements (name, user_id, game_id, achieved)
		 VALUES ('first', $1, 1, TRUE) ON CONFLICT DO NOTHING`,
	}
	for _, stmt := range stmts {
		_, err := testDB.Exec(ctx, stmt, publicGamesUserID)
		require.NoError(t, err)
	}
}

// seedPublicBook inserts a wishlist book via SQL (books' services are
// internal).
func seedPublicBook(t *testing.T, title string) string {
	t.Helper()
	ctx := context.Background()

	var bookID string
	require.NoError(t, testDB.QueryRow(ctx, `
		INSERT INTO books.books (title, authors) VALUES ($1, '{Public Author}')
		RETURNING id
	`, title).Scan(&bookID))

	_, err := testDB.Exec(ctx, `
		INSERT INTO books.user_books (user_id, book_id, status, tags)
		VALUES ($1, $2, 'to-read', '{favourite}')
		ON CONFLICT (user_id, book_id) DO NOTHING
	`, publicReadingUserID, bookID)
	require.NoError(t, err)
	return bookID
}

// seedPublicFeed inserts a feed for publicReadingUserID via SQL.
func seedPublicFeed(t *testing.T, title, url string) {
	t.Helper()
	ctx := context.Background()

	_, err := testDB.Exec(ctx, `
		INSERT INTO feeds.feeds (user_id, url, title) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, url) DO UPDATE SET title = EXCLUDED.title
	`, publicReadingUserID, url, title)
	require.NoError(t, err)
}

// newPublicClient returns a client with no auth cookie.
func newPublicClient(
	t *testing.T,
) dashboardv1connect.PublicGamesDashboardServiceClient {
	t.Helper()
	ts := httptest.NewServer(getRoutes())
	t.Cleanup(ts.Close)
	return dashboardv1connect.NewPublicGamesDashboardServiceClient(
		connect.NewClient(connecthttp.NewTransport(
			http.DefaultClient,
			ts.URL,
			connecthttp.WithReadMaxBytes(0),
		)),
	)
}

func newPublicReadingClient(
	t *testing.T,
) dashboardv1connect.PublicReadingDashboardServiceClient {
	t.Helper()
	ts := httptest.NewServer(getRoutes())
	t.Cleanup(ts.Close)
	return dashboardv1connect.NewPublicReadingDashboardServiceClient(
		connect.NewClient(connecthttp.NewTransport(
			http.DefaultClient,
			ts.URL,
			connecthttp.WithReadMaxBytes(0),
		)),
	)
}

func TestGetSharedSteam_Success(t *testing.T) {
	ensureProfileShare(t)
	seedPublicSteamData(t)

	client := newPublicClient(t)
	resp, err := client.GetSharedSteam(
		context.Background(),
		&dashboardv1.GetSharedSteamRequest{Token: publicGamesToken},
	)
	require.NoError(t, err)
	require.NotNil(t, resp.Steam)
	assert.NotEmpty(t, resp.LastSyncedAt)
	assert.Equal(t, publicDisplayName, resp.DisplayName)
	total := len(resp.Steam.NotStarted) +
		len(resp.Steam.InProgress) +
		len(resp.Steam.Completed)
	assert.Positive(t, total, "seeded library should contain games")
}

func TestGetSharedSteam_InvalidDateRange(t *testing.T) {
	ensureProfileShare(t)
	seedPublicSteamData(t)

	// Malformed dates fall back to the default one-year window.
	client := newPublicClient(t)
	resp, err := client.GetSharedSteam(
		context.Background(),
		&dashboardv1.GetSharedSteamRequest{
			Token:     publicGamesToken,
			DateStart: "not-a-date",
			DateEnd:   "also-not-a-date",
		},
	)
	require.NoError(t, err)
	require.NotNil(t, resp.Steam)
}

func TestGetSharedSteam_UnknownToken(t *testing.T) {
	ensureProfileShare(t)

	client := newPublicClient(t)
	_, err := client.GetSharedSteam(
		context.Background(),
		&dashboardv1.GetSharedSteamRequest{Token: "definitely-not-a-token"},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestGetSharedSteam_EmptyToken(t *testing.T) {
	ensureProfileShare(t)

	client := newPublicClient(t)
	_, err := client.GetSharedSteam(
		context.Background(),
		&dashboardv1.GetSharedSteamRequest{},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestGetSharedSteam_WrongKindToken(t *testing.T) {
	ensureProfileShare(t)

	// The reading token must not resolve on the games endpoint.
	client := newPublicClient(t)
	_, err := client.GetSharedSteam(
		context.Background(),
		&dashboardv1.GetSharedSteamRequest{Token: publicReadingToken},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestGetSharedSteamGame_Success(t *testing.T) {
	ensureProfileShare(t)
	seedPublicSteamData(t)

	client := newPublicClient(t)
	resp, err := client.GetSharedSteamGame(
		context.Background(),
		&dashboardv1.GetSharedSteamGameRequest{
			Token: publicGamesToken, GameId: 1,
		},
	)
	require.NoError(t, err)
	require.NotNil(t, resp.Data)
	require.NotNil(t, resp.Data.Game)
}

func TestGetSharedSteamGame_UnknownGame(t *testing.T) {
	ensureProfileShare(t)
	seedPublicSteamData(t)

	client := newPublicClient(t)
	_, err := client.GetSharedSteamGame(
		context.Background(),
		&dashboardv1.GetSharedSteamGameRequest{
			Token: publicGamesToken, GameId: 999999,
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestGetSharedSteamGame_UnknownToken(t *testing.T) {
	ensureProfileShare(t)

	client := newPublicClient(t)
	_, err := client.GetSharedSteamGame(
		context.Background(),
		&dashboardv1.GetSharedSteamGameRequest{
			Token: "definitely-not-a-token", GameId: 1,
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestGetSharedRecentlyActiveGames_Success(t *testing.T) {
	ensureProfileShare(t)
	seedPublicSteamData(t)

	client := newPublicClient(t)
	resp, err := client.GetSharedRecentlyActiveGames(
		context.Background(),
		&dashboardv1.GetSharedRecentlyActiveGamesRequest{
			Token: publicGamesToken,
		},
	)
	require.NoError(t, err)
	assert.NotNil(t, resp.Games)
}

func TestGetSharedRecentlyActiveGames_UnknownToken(t *testing.T) {
	ensureProfileShare(t)

	client := newPublicClient(t)
	_, err := client.GetSharedRecentlyActiveGames(
		context.Background(),
		&dashboardv1.GetSharedRecentlyActiveGamesRequest{
			Token: "definitely-not-a-token",
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestGetSharedLibrary_Success(t *testing.T) {
	ensureProfileShare(t)
	bookID := seedPublicBook(t, "Dashboard Test Book")

	client := newPublicReadingClient(t)
	resp, err := client.GetSharedLibrary(
		context.Background(),
		&dashboardv1.GetSharedLibraryRequest{Token: publicReadingToken},
	)
	require.NoError(t, err)
	require.NotNil(t, resp.Library)
	require.NotEmpty(t, resp.Library.Wishlist)
	assert.Equal(t, publicDisplayName, resp.DisplayName)

	var found bool
	for _, ub := range resp.Library.Wishlist {
		if ub.BookId == bookID {
			found = true
		}
	}
	assert.True(t, found, "seeded book should be in the shared wishlist")
}

func TestGetSharedLibrary_UnknownToken(t *testing.T) {
	ensureProfileShare(t)

	client := newPublicReadingClient(t)
	_, err := client.GetSharedLibrary(
		context.Background(),
		&dashboardv1.GetSharedLibraryRequest{Token: "definitely-not-a-token"},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestGetSharedLibrary_WrongKindToken(t *testing.T) {
	ensureProfileShare(t)

	client := newPublicReadingClient(t)
	_, err := client.GetSharedLibrary(
		context.Background(),
		&dashboardv1.GetSharedLibraryRequest{Token: publicGamesToken},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestGetSharedBooksProgress_Success(t *testing.T) {
	ensureProfileShare(t)

	client := newPublicReadingClient(t)
	resp, err := client.GetSharedBooksProgress(
		context.Background(),
		&dashboardv1.GetSharedBooksProgressRequest{
			Token: publicReadingToken,
		},
	)
	require.NoError(t, err)
	require.NotNil(t, resp.Progress)
	assert.NotEmpty(t, resp.Progress.DateStart)
	assert.NotEmpty(t, resp.Progress.DateEnd)
}

func TestGetSharedSeries_Success(t *testing.T) {
	ensureProfileShare(t)

	client := newPublicReadingClient(t)
	resp, err := client.GetSharedSeries(
		context.Background(),
		&dashboardv1.GetSharedSeriesRequest{Token: publicReadingToken},
	)
	require.NoError(t, err)
	for _, s := range resp.Series {
		assert.Equal(t, booksv1.SeriesState_SERIES_STATE_IN_PROGRESS, s.State)
	}
}

func TestGetSharedSeries_UnknownToken(t *testing.T) {
	ensureProfileShare(t)

	client := newPublicReadingClient(t)
	_, err := client.GetSharedSeries(
		context.Background(),
		&dashboardv1.GetSharedSeriesRequest{Token: "definitely-not-a-token"},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestGetSharedBooksProgress_UnknownToken(t *testing.T) {
	ensureProfileShare(t)

	client := newPublicReadingClient(t)
	_, err := client.GetSharedBooksProgress(
		context.Background(),
		&dashboardv1.GetSharedBooksProgressRequest{
			Token: "definitely-not-a-token",
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestGetSharedFeedsSummary_Success(t *testing.T) {
	ensureProfileShare(t)
	seedPublicFeed(
		t, "Dashboard Test Feed",
		"https://u:p@example.com/private/dashboard-test-feed?token=secret",
	)

	client := newPublicReadingClient(t)
	resp, err := client.GetSharedFeedsSummary(
		context.Background(),
		&dashboardv1.GetSharedFeedsSummaryRequest{
			Token: publicReadingToken,
		},
	)
	require.NoError(t, err)

	var found bool
	for _, feed := range resp.Feeds {
		if feed.Title == "Dashboard Test Feed" &&
			feed.Url == "https://example.com" {
			found = true
		}
	}
	assert.True(t, found, "seeded feed should be shared with its origin only")
}

func TestGetSharedFeedsSummary_UnknownToken(t *testing.T) {
	ensureProfileShare(t)

	client := newPublicReadingClient(t)
	_, err := client.GetSharedFeedsSummary(
		context.Background(),
		&dashboardv1.GetSharedFeedsSummaryRequest{
			Token: "definitely-not-a-token",
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}
