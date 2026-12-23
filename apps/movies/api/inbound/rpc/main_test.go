package rpc_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	movies "tools.xdoubleu.com/apps/movies/api"
	"tools.xdoubleu.com/apps/movies/api/internal/movietest"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
	moviesv1 "tools.xdoubleu.com/gen/movies/v1"
	"tools.xdoubleu.com/gen/movies/v1/moviesv1connect"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/testhelper"
	"tools.xdoubleu.com/internal/platform/family"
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
	os.Exit(m.Run())
}

//nolint:unparam //callers name the user they act as
func newApp(uid string, client services.Catalog) *movies.Movies {
	return movietest.NewApp(testDB, uid, client)
}

// newClient serves an app acting as uid; the user's backlog is emptied first.
func newClient(
	t *testing.T,
	uid string,
	client services.Catalog,
) moviesv1connect.MoviesServiceClient {
	t.Helper()
	return movietest.NewClient(t, testDB, uid, client)
}

// newKeepingClient serves an app acting as uid without clearing its backlog.
func newKeepingClient(
	t *testing.T,
	uid string,
	client services.Catalog,
) moviesv1connect.MoviesServiceClient {
	t.Helper()
	return movietest.NewKeepingClient(t, testDB, uid, client)
}

// seasonlessTMDB returns series without seasons, as a pre-seasons add did.
type seasonlessTMDB struct{ fakeTMDB }

func (f seasonlessTMDB) GetSeries(
	ctx context.Context,
	id int64,
) (*services.CatalogTitle, error) {
	t, err := f.fakeTMDB.GetSeries(ctx, id)
	if t != nil {
		t.Seasons = nil
	}
	return t, err
}

// downTMDB fails every series lookup.
type downTMDB struct{ fakeTMDB }

func (downTMDB) GetSeries(context.Context, int64) (*services.CatalogTitle, error) {
	return nil, errors.New("tmdb down")
}

func code(err error) connect.Code { return movietest.Code(err) }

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

func list(
	t *testing.T,
	c moviesv1connect.MoviesServiceClient,
	req *moviesv1.ListBacklogRequest,
) []string {
	t.Helper()
	return movietest.List(t, c, req)
}

func date(s string) *time.Time {
	d, _ := time.Parse(time.DateOnly, s)
	return &d
}
