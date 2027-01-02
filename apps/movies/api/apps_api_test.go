package movies_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/clients/consumptionclient"
	"tools.xdoubleu.com/common/api/consumption"
	"tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/logging"
)

type everyoneAllowed struct{}

func (everyoneAllowed) TemplateAccess(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		//nolint:exhaustruct // only the app's name matters
		user := domain.User{ID: "taste", Role: domain.RoleService}
		next(w, r.WithContext(
			context.WithValue(r.Context(), constants.UserContextKey, user),
		))
	}
}

func TestAppsAskMovies(t *testing.T) {
	ctx := t.Context()
	const uid = "movies-apps-client-user"
	_, err := testDB.Exec(ctx, "DELETE FROM movies.user_titles WHERE user_id = $1", uid)
	require.NoError(t, err)
	app := newApp(uid, fakeTMDB{})

	mux := http.NewServeMux()
	app.RoutesForApps(gate.New(
		mux, logging.NewNopLogger(), everyoneAllowed{}, access.Of("movies"),
	))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	c := consumptionclient.NewClient("movies", ts.URL, "key")

	match, err := c.FindTitle(ctx, uid, "movie", "Matrix", 1999)
	require.NoError(t, err)
	require.NotNil(t, match)
	assert.Equal(t, "movie:603", match.Ref)
	assert.Equal(t, "The Matrix", match.Title)

	require.NoError(t, c.WantTitle(ctx, uid, match.Ref))
	backlog, err := c.ListBacklog(ctx, uid)
	require.NoError(t, err)
	require.Len(t, backlog, 1)
	assert.Equal(t, "The Matrix", backlog[0].Title)

	require.NoError(t, c.MarkTitleSeen(ctx, uid, match.Ref,
		consumption.Seen{Rating: 5, UnknownDate: false}))
	events, err := c.ListConsumption(ctx, uid)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, "The Matrix", events[0].Title)
	assert.Equal(t, "rated 5★", events[0].Reason)

	subjects, err := c.ListSharedSubjects(ctx)
	require.NoError(t, err)
	assert.NotNil(t, subjects)
}
