package books_test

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

func TestAppsAskBooks(t *testing.T) {
	ctx := t.Context()
	const uid = "books-apps-client-user"
	_, err := testDB.Exec(ctx, "DELETE FROM books.user_books WHERE user_id = $1", uid)
	require.NoError(t, err)

	mux := http.NewServeMux()
	testApp.RoutesForApps(gate.New(
		mux, logging.NewNopLogger(), everyoneAllowed{}, access.Of("books"),
	))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	c := consumptionclient.NewClient("books", ts.URL, "key")

	match, err := c.FindBook(ctx, uid, "Odyssey", "Homer")
	require.NoError(t, err)
	require.NotNil(t, match)
	assert.Equal(t, "hardcover:9780140447934", match.Ref)
	assert.Equal(t, "The Odyssey", match.Title)

	require.NoError(t, c.WantBook(ctx, uid, match.Ref))
	backlog, err := c.ListBacklog(ctx, uid)
	require.NoError(t, err)
	require.Len(t, backlog, 1)
	assert.Equal(t, "The Odyssey", backlog[0].Title)

	require.NoError(t, c.MarkBookSeen(ctx, uid, match.Ref,
		consumption.Seen{Rating: 4, UnknownDate: false}))
	events, err := c.ListConsumption(ctx, uid)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, "The Odyssey", events[0].Title)
	assert.Equal(t, consumption.Signal(1), events[0].Signal)

	require.Error(t, c.WantBook(ctx, uid, "nowhere"))
	require.Error(t, c.MarkBookSeen(ctx, uid, "nowhere",
		consumption.Seen{Rating: 0, UnknownDate: false}))
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = c.ListConsumption(cancelled, uid)
	require.Error(t, err)
}
