package games_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/api/internal/services"
	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/clients/consumptionclient"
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

func TestAppsAskGames(t *testing.T) {
	ctx := t.Context()
	const uid = "games-apps-client-user"
	_, err := testDB.Exec(ctx, "DELETE FROM games.steam_games WHERE user_id = $1", uid)
	require.NoError(t, err)
	_, err = testDB.Exec(ctx, `
		INSERT INTO games.steam_games (id, user_id, name, playtime_forever)
		VALUES (753640, $1, 'Outer Wilds', 0)`, uid)
	require.NoError(t, err)
	testApp.TestSeeds().SetStore(t, fakeStore{
		items: []services.StoreItem{
			{ID: 753640, Name: "Outer Wilds", Type: "app", ImageURL: ""},
		},
		err: nil, reviews: 4200, reviewsErr: nil,
	})

	mux := http.NewServeMux()
	testApp.RoutesForApps(gate.New(
		mux, logging.NewNopLogger(), everyoneAllowed{}, access.Of("games"),
	))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	c := consumptionclient.NewClient("games", ts.URL, "key")

	events, err := c.ListConsumption(ctx, uid)
	require.NoError(t, err)
	assert.NotNil(t, events)
	backlog, err := c.ListBacklog(ctx, uid)
	require.NoError(t, err)
	require.Len(t, backlog, 1)
	assert.Equal(t, "Outer Wilds", backlog[0].Title)

	match, err := c.FindGame(ctx, uid, "Outer Wilds")
	require.NoError(t, err)
	require.NotNil(t, match)
	assert.Equal(t, "753640", match.Ref)
	assert.True(t, match.Known)
}
