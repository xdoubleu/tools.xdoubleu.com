package movies_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	movies "tools.xdoubleu.com/apps/movies/api"
	"tools.xdoubleu.com/apps/movies/api/internal/movietest"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/family"
	"tools.xdoubleu.com/common/api/jobqueue"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
	"tools.xdoubleu.com/common/api/testhelper"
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
