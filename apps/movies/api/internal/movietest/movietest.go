// Package movietest sets up the movies app on the test database, over a fake
// catalog.
package movietest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/require"

	movies "tools.xdoubleu.com/apps/movies/api"
	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
	moviesv1 "tools.xdoubleu.com/gen/movies/v1"
	"tools.xdoubleu.com/gen/movies/v1/moviesv1connect"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/family"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
)

// UserID is the usual signed-in user in tests.
const UserID = "movies-test-user"

const (
	season1 = "Season 1"
	season2 = "Season 2"
)

// TMDB serves a fixed catalog; unknown IDs are tmdb.ErrNotFound.
type TMDB struct{}

func date(s string) *time.Time {
	d, _ := time.Parse(time.DateOnly, s)
	return &d
}

func intPtr(n int) *int { return &n }

//nolint:gochecknoglobals,mnd //fixed fake catalog
var catalog = []services.CatalogTitle{
	{
		MediaType: domain.MediaTypeMovie, TMDBID: 603, Title: "The Matrix",
		OriginalTitle: "The Matrix", ReleaseDate: date("1999-03-30"),
		PosterPath: "/matrix.jpg", Overview: "Neo learns the truth.",
		Genres: []string{"Action", "Science Fiction"}, Runtime: intPtr(136),
		SeasonCount: nil, Seasons: nil, VoteCount: 25000,
		WatchLink: "https://www.themoviedb.org/movie/603/watch?locale=BE",
		Providers: []services.CatalogProvider{
			{ID: 8, Name: "Netflix", LogoPath: "/netflix.jpg",
				OfferType: domain.OfferFlatrate, DisplayPriority: 0},
			{ID: 350, Name: "Apple TV", LogoPath: "/appletv.jpg",
				OfferType: domain.OfferRent, DisplayPriority: 2},
			{ID: 119, Name: "Prime Video", LogoPath: "/prime.jpg",
				OfferType: domain.OfferFlatrate, DisplayPriority: 1},
		},
	},
	{
		MediaType: domain.MediaTypeMovie, TMDBID: 129, Title: "Spirited Away",
		OriginalTitle: "千と千尋の神隠し", ReleaseDate: date("2001-07-20"),
		PosterPath: "/spirited.jpg", Overview: "A girl in a spirit world.",
		Genres: []string{"Animation"}, Runtime: intPtr(125), SeasonCount: nil,
		Seasons:   nil,
		WatchLink: "", Providers: nil, VoteCount: 0,
	},
	{
		MediaType: domain.MediaTypeSeries, TMDBID: 1396, Title: "Breaking Bad",
		OriginalTitle: "Breaking Bad", ReleaseDate: date("2008-01-20"),
		PosterPath: "/bb.jpg", Overview: "A teacher turns cook.",
		Genres: []string{"Drama"}, Runtime: nil, SeasonCount: intPtr(4),
		Seasons: []services.CatalogSeason{
			{Number: 0, Name: "Specials", AirDate: nil, EpisodeCount: 9},
			{Number: 1, Name: season1, AirDate: date("2008-01-20"), EpisodeCount: 7},
			{Number: 2, Name: season2, AirDate: date("2009-03-08"), EpisodeCount: 13},
			{Number: 3, Name: "Season 3", AirDate: date("2099-01-01"), EpisodeCount: 0},
			{Number: 4, Name: "Season 4", AirDate: nil, EpisodeCount: 0},
		},
		WatchLink: "", Providers: nil, VoteCount: 0,
	},
	{
		MediaType: domain.MediaTypeSeries, TMDBID: 70523, Title: "Dark",
		OriginalTitle: "Dark", ReleaseDate: date("2017-12-01"), PosterPath: "",
		Overview: "", Genres: nil, Runtime: nil, SeasonCount: intPtr(2),
		Seasons: []services.CatalogSeason{
			{Number: 1, Name: season1, AirDate: date("2017-12-01"), EpisodeCount: 10},
			{Number: 2, Name: season2, AirDate: date("2019-06-21"), EpisodeCount: 8},
		},
		WatchLink: "https://www.themoviedb.org/tv/70523/watch?locale=BE",
		Providers: []services.CatalogProvider{
			{ID: 99, Name: "Ad TV", LogoPath: "", OfferType: domain.OfferAds,
				DisplayPriority: 5},
		},
		VoteCount: 0,
	},
	{
		MediaType: domain.MediaTypeSeries, TMDBID: 136315, Title: "The Bear",
		OriginalTitle: "The Bear", ReleaseDate: date("2022-06-23"), PosterPath: "",
		Overview: "", Genres: nil, Runtime: nil, SeasonCount: intPtr(2),
		Seasons: []services.CatalogSeason{
			{Number: 1, Name: season1, AirDate: date("2022-06-23"), EpisodeCount: 8},
			{Number: 2, Name: season2, AirDate: date("2099-06-22"), EpisodeCount: 0},
		},
		WatchLink: "", Providers: nil, VoteCount: 0,
	},
	{
		MediaType: domain.MediaTypeSeries, TMDBID: 95396, Title: "Severance",
		OriginalTitle: "Severance", ReleaseDate: date("2022-02-18"), PosterPath: "",
		Overview: "", Genres: nil, Runtime: nil, SeasonCount: intPtr(1),
		Seasons: []services.CatalogSeason{
			{Number: 1, Name: season1, AirDate: date("2022-02-18"), EpisodeCount: 9},
		},
		WatchLink: "", Providers: nil, VoteCount: 0,
	},
	{
		MediaType: domain.MediaTypeSeries, TMDBID: 83867, Title: "Andor",
		OriginalTitle: "Andor", ReleaseDate: date("2022-09-21"), PosterPath: "",
		Overview: "", Genres: nil, Runtime: nil, SeasonCount: intPtr(1),
		Seasons: []services.CatalogSeason{
			{Number: 1, Name: season1, AirDate: date("2022-09-21"), EpisodeCount: 12},
		},
		WatchLink: "", Providers: nil, VoteCount: 0,
	},
	{
		MediaType: domain.MediaTypeMovie, TMDBID: 999, Title: "Avatar 5",
		OriginalTitle: "Avatar 5", ReleaseDate: nil, PosterPath: "",
		Overview: "", Genres: nil, Runtime: nil, SeasonCount: nil, Seasons: nil,
		WatchLink: "", Providers: nil, VoteCount: 0,
	},
}

func (TMDB) Search(_ context.Context, query string) ([]services.CatalogTitle, error) {
	var out []services.CatalogTitle
	for _, t := range catalog {
		if strings.Contains(strings.ToLower(t.Title), strings.ToLower(query)) {
			t.Overview, t.Genres, t.Runtime, t.SeasonCount = "", nil, nil, nil
			t.Seasons = nil
			out = append(out, t)
		}
	}
	return out, nil
}

func (TMDB) find(mediaType string, id int64) (*services.CatalogTitle, error) {
	for _, t := range catalog {
		if t.MediaType == mediaType && t.TMDBID == id {
			return &t, nil
		}
	}
	return nil, services.ErrNotInCatalog
}

//nolint:mnd //fixture data
func (TMDB) ListRegionProviders(
	context.Context,
) ([]services.CatalogRegionProvider, error) {
	return []services.CatalogRegionProvider{
		{ID: 8, Name: "Netflix", LogoPath: "/netflix.jpg"},
		{ID: 119, Name: "Prime Video", LogoPath: "/prime.jpg"},
	}, nil
}

func (f TMDB) GetMovie(_ context.Context, id int64) (*services.CatalogTitle, error) {
	return f.find(domain.MediaTypeMovie, id)
}

func (f TMDB) GetSeries(_ context.Context, id int64) (*services.CatalogTitle, error) {
	return f.find(domain.MediaTypeSeries, id)
}

// Migrate applies the movies migrations to a fresh schema and returns the
// test database.
func Migrate() postgres.DB {
	db := testhelper.ConnectTestDB(testhelper.NewTestConfig().DBDsn)

	ctx := context.Background()
	if _, err := db.Exec(ctx, "DROP SCHEMA IF EXISTS movies CASCADE"); err != nil {
		panic(err)
	}
	// Tests share one database; ensure the family tables exist.
	if _, err := db.Exec(ctx, `
		CREATE SCHEMA IF NOT EXISTS global;
		CREATE TABLE IF NOT EXISTS global.families (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE TABLE IF NOT EXISTS global.family_members (
			user_id TEXT PRIMARY KEY,
			family_id UUID NOT NULL REFERENCES global.families (id) ON DELETE CASCADE,
			joined_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			display_name TEXT NOT NULL DEFAULT ''
		)`); err != nil {
		panic(err)
	}
	if err := NewApp(db, UserID, TMDB{}).ApplyMigrations(ctx, db); err != nil {
		panic(err)
	}
	return db
}

// NewApp builds the app acting as uid over client.
func NewApp(db postgres.DB, uid string, client services.Catalog) *movies.Movies {
	return movies.NewWithTMDB(
		context.Background(),
		sharedmocks.NewMockedAuthService(uid),
		logging.NewNopLogger(),
		testhelper.NewTestConfig(),
		db,
		family.NewFamilyRepository(db),
		client,
	)
}

// NewClient serves an app acting as uid; the user's backlog is emptied first.
func NewClient(
	t *testing.T,
	db postgres.DB,
	uid string,
	client services.Catalog,
) moviesv1connect.MoviesServiceClient {
	t.Helper()
	_, err := db.Exec(context.Background(),
		"DELETE FROM movies.user_titles WHERE user_id = $1", uid)
	if err != nil {
		t.Fatal(err)
	}
	return NewKeepingClient(t, db, uid, client)
}

// NewKeepingClient serves an app acting as uid without clearing its backlog.
func NewKeepingClient(
	t *testing.T,
	db postgres.DB,
	uid string,
	client services.Catalog,
) moviesv1connect.MoviesServiceClient {
	t.Helper()
	ts := httptest.NewServer(gatetest.BuildMux(NewApp(db, uid, client)))
	t.Cleanup(ts.Close)
	return moviesv1connect.NewMoviesServiceClient(
		connect.NewClient(
			connecthttp.NewTransport(
				http.DefaultClient,
				ts.URL,
				connecthttp.WithReadMaxBytes(0),
			),
		),
	)
}

// Code returns err's RPC code.
func Code(err error) connect.Code {
	var ce *connect.Error
	if errors.As(err, &ce) {
		return ce.Code()
	}
	return connect.CodeUnknown
}

// Add puts a title on the backlog.
func Add(
	t *testing.T,
	c moviesv1connect.MoviesServiceClient,
	mediaType string,
	id int64,
	status string,
) *moviesv1.BacklogEntry {
	t.Helper()
	resp, err := c.AddTitle(
		context.Background(),
		&moviesv1.AddTitleRequest{MediaType: mediaType, TmdbId: id, Status: status},
	)
	require.NoError(t, err)
	return resp.Entry
}

// List returns the titles of the matching backlog entries.
func List(
	t *testing.T,
	c moviesv1connect.MoviesServiceClient,
	req *moviesv1.ListBacklogRequest,
) []string {
	t.Helper()
	resp, err := c.ListBacklog(context.Background(), req)
	require.NoError(t, err)
	titles := make([]string, len(resp.Entries))
	for i, e := range resp.Entries {
		titles[i] = e.Title
	}
	return titles
}
