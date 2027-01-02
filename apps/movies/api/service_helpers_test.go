package movies_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/apps/movies/api/internal/movietest"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
	iapp "tools.xdoubleu.com/common/api/app"
	"tools.xdoubleu.com/common/api/kit/database"
)

// movieClient calls the movies service directly as one user.
type movieClient struct {
	t   *testing.T
	svc *services.MovieService
	uid string
}

// newClient serves the service acting as uid, with an empty backlog.
func newClient(
	t *testing.T,
	uid string,
	client services.Catalog,
) *movieClient {
	t.Helper()
	movietest.Clean(t, testDB, uid)
	return newKeepingClient(t, uid, client)
}

// newKeepingClient serves the service acting as uid without clearing its backlog.
func newKeepingClient(
	t *testing.T,
	uid string,
	client services.Catalog,
) *movieClient {
	t.Helper()
	return &movieClient{
		t:   t,
		svc: movietest.Service(testDB, uid, client),
		uid: uid,
	}
}

// owner is the key of the caller's solo or, when shared, family list.
func (c *movieClient) owner(shared bool) string {
	c.t.Helper()
	uid, err := c.svc.Owner(c.t.Context(), c.uid, shared)
	require.NoError(c.t, err)
	return uid
}

func idOf(t *testing.T, raw string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(raw)
	require.NoError(t, err)
	return id
}

func add(
	t *testing.T,
	c *movieClient,
	mediaType string,
	id int64,
	status string,
) *domain.Entry {
	t.Helper()
	e, err := c.svc.Add(c.t.Context(), c.owner(false), mediaType, id, status, false)
	require.NoError(t, err)
	return e
}

//nolint:unparam // status kept explicit for readability
func addWith(
	t *testing.T,
	c *movieClient,
	mediaType string,
	id int64,
	status string,
	shared, unknownDate bool,
) *domain.Entry {
	t.Helper()
	e, err := c.svc.Add(
		c.t.Context(), c.owner(shared), mediaType, id, status, unknownDate,
	)
	require.NoError(t, err)
	return e
}

func getTitle(t *testing.T, c *movieClient, id string) *domain.Entry {
	t.Helper()
	e, err := c.svc.Get(c.t.Context(), c.owner(false), idOf(t, id))
	require.NoError(t, err)
	return e
}

func listEntries(
	t *testing.T, c *movieClient, shared bool, f domain.ListFilter,
) ([]domain.Entry, bool) {
	t.Helper()
	entries, more, err := c.svc.List(c.t.Context(), c.owner(shared), f)
	require.NoError(t, err)
	return entries, more
}

//nolint:unparam // shared kept for symmetry with listEntries
func list(
	t *testing.T, c *movieClient, shared bool, f domain.ListFilter,
) []string {
	t.Helper()
	entries, _ := listEntries(t, c, shared, f)
	titles := make([]string, len(entries))
	for i, e := range entries {
		titles[i] = e.Title.Title
	}
	return titles
}

func stars(n int) *int { return &n }

func rate(c *movieClient, id string, rating *int) (*domain.Entry, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return nil, iapp.NewBadRequestError("invalid id")
	}
	return c.svc.SetRating(c.t.Context(), c.owner(false), parsed, rating)
}

func setServices(
	t *testing.T,
	c *movieClient,
	ids ...int64,
) []int64 {
	t.Helper()
	got, err := c.svc.SetSettings(c.t.Context(), c.owner(false), ids)
	require.NoError(t, err)
	return got
}

func getServices(t *testing.T, c *movieClient) []int64 {
	t.Helper()
	got, err := c.svc.Settings(c.t.Context(), c.owner(false))
	require.NoError(t, err)
	return got
}

func requireBadRequest(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	var bad *iapp.HTTPError
	require.ErrorAs(t, err, &bad)
	assert.Equal(t, http.StatusBadRequest, bad.Status)
}

func requireNotFound(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
}

func watchStrings(watchedAt []*time.Time) []string {
	out := make([]string, len(watchedAt))
	for i, w := range watchedAt {
		if w != nil {
			out[i] = w.UTC().Format(time.RFC3339)
		}
	}
	return out
}

func date(s string) *time.Time {
	d, _ := time.Parse(time.DateOnly, s)
	return &d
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

// clearEntries empties every user's backlog so global catalog maintenance tests
// start clean.
func clearEntries(t *testing.T) {
	t.Helper()
	_, err := testDB.Exec(context.Background(), "DELETE FROM movies.user_titles")
	require.NoError(t, err)
}
