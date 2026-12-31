package movies_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	movies "tools.xdoubleu.com/apps/movies/api"
	"tools.xdoubleu.com/apps/movies/api/internal/movietest"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
	moviesv1 "tools.xdoubleu.com/gen/movies/v1"
	"tools.xdoubleu.com/gen/movies/v1/moviesv1connect"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/family"
	"tools.xdoubleu.com/platform/api/jobqueue"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
)

const (
	userID      = movietest.UserID
	otherUserID = "movies-test-other-user"
)

type fakeTMDB = movietest.TMDB

//nolint:gochecknoglobals //needed for tests
var (
	testDB     postgres.DB
	testCfg    config.Config
	testFamily *family.Repository
)

func TestMain(m *testing.M) {
	testCfg = testhelper.NewTestConfig()
	testDB = movietest.Migrate()
	testFamily = family.NewFamilyRepository(testDB)
	if err := jobqueue.CreateTable(context.Background(), testDB); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func newApp(uid string, client services.Catalog) *movies.Movies {
	return movietest.NewApp(testDB, uid, client)
}

// newClient serves an app acting as uid; the user's backlog is emptied first.
//
//nolint:unparam //same shape as the rpc package's helper
func newClient(
	t *testing.T,
	uid string,
	client services.Catalog,
) moviesv1connect.MoviesServiceClient {
	t.Helper()
	return movietest.NewClient(t, testDB, uid, client)
}

func TestAppMetadata(t *testing.T) {
	a := newApp(userID, nil)
	assert.Equal(t, "movies", a.GetName())
	assert.Equal(t, "Movies & Series", a.GetDisplayName())
	assert.NoError(t, a.Start())
}

func TestNew_WithoutKeyDisablesTMDB(t *testing.T) {
	cfg := testCfg
	cfg.TMDBAPIKey = ""
	a := movies.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(
			userID,
		),
		logging.NewNopLogger(),
		cfg,
		testDB,
		testFamily,
	)
	assert.NotNil(t, a)

	cfg.TMDBAPIKey = "token"
	assert.NotNil(t, movies.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(
			userID,
		),
		logging.NewNopLogger(),
		cfg,
		testDB,
		testFamily,
	))
}

func add(
	t *testing.T,
	c moviesv1connect.MoviesServiceClient,
	mediaType string,
	id int64,
	status string,
) *moviesv1.BacklogEntry {
	t.Helper()
	return movietest.Add(t, c, mediaType, id, status)
}

func stars(n int32) *int32 { return &n }

func rate(
	c moviesv1connect.MoviesServiceClient,
	id string,
	rating *int32,
) (*moviesv1.BacklogEntry, error) {
	resp, err := c.SetRating(
		context.Background(),
		&moviesv1.SetRatingRequest{Id: id, Rating: rating},
	)
	if err != nil {
		return nil, err
	}
	return resp.Entry, nil
}

func setServices(
	t *testing.T,
	c moviesv1connect.MoviesServiceClient,
	ids ...int64,
) {
	t.Helper()
	_, err := c.SetSettings(
		context.Background(),
		&moviesv1.SetSettingsRequest{ProviderIds: ids},
	)
	require.NoError(t, err)
}
