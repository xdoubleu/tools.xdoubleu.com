package http_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/connections/api/internal/connectionstest"
)

const (
	endingSoon = `{"access_token":"old","refresh_token":"renew-1","expires_in":30}`
	renewed    = `{"access_token":"new","refresh_token":"renew-2","expires_in":3600}`
)

func steamOf(p person) string { return "/people/" + p.id + "/steam/token" }

func TestAnAppGetsOnlyWhatIsListed(t *testing.T) {
	w := newWorld(t)
	admin := someone("factory_admin")
	me := someone("games")
	w.connectsSteam(me)
	w.connects(admin, "/platform/github", githubToken, lasting)
	w.inPocketID(me, false, "games", "factory", "food")

	assert.Equal(t, steamID, w.gets("games", steamOf(me)))
	assert.Equal(t, "token-1", w.gets("factory", "/platform/github/token"))
	assert.Equal(t, "token-1", w.gets("alerts", "/platform/github/token"))
	assert.Equal(t, notFound, w.askStatus("alerts", "/platform/sentry/token"))

	for _, tt := range []struct {
		app  asker
		path string
		want int
	}{
		{"learningpaths", steamOf(me), refused},
		{"factory", steamOf(me), refused},
		{"food", steamOf(me), refused},
		{"", steamOf(me), refused},
		{"learningpaths", "/platform/github/token", refused},
		{"games", "/platform/github/token", refused},
		{"factory", "/platform/sentry/token", notFound},
		{"factory", "/platform/todoist/token", notFound},
		{"factory", "/people/" + me.id + "/github/token", notFound},
		{"factory", "/platform/unknown/token", notFound},
		{"alerts", steamOf(me), refused},
		{"alerts", "/platform/todoist/token", notFound},
		{"alerts", "/platform/unknown/token", notFound},
		{"games", "/people/me/steam/token", invalid},
		{"games", steamOf(someone("")), outOfOrder},
		{"games", "/personal", notFound},
	} {
		status, body := w.ask(tt.app, tt.path)
		assert.Equal(t, tt.want, status, "%s %s", tt.app, tt.path)
		assert.NotContains(t, body, "token-1")
	}
}

func TestAPersonHasToBeInTheAppNow(t *testing.T) {
	w := newWorld(t)
	me := someone("games")
	w.connectsSteam(me)
	at := "GET pocket-id/api/admin/users/" + me.id
	status := func() int {
		got, _ := w.ask("games", steamOf(me))
		return got
	}

	w.inPocketID(me, false, "games")
	assert.Equal(t, ok, status())
	assert.Equal(t, "Bearer access-1", w.asked(at)[0].Header.Get("Authorization"))
	user, pass, authed := w.asked(pocketIDToken)[0].BasicAuth()
	assert.True(t, authed)
	assert.Equal(t, "connections-api", user)
	assert.Equal(t, "client-secret", pass)
	assert.Empty(t, w.asked(at)[0].Header.Get("X-Api-Key"))
	assert.Len(t, w.asked(pocketIDToken), 1, "the token is kept")
	assert.Equal(t, ok, status())
	assert.Len(t, w.asked(pocketIDToken), 1)
	w.inPocketID(me, false, "polls", "games_admin")
	assert.Equal(t, notFound, status(), "left the group")
	w.inPocketID(me, true, "games")
	assert.Equal(t, notFound, status(), "disabled")
	w.answers(at, notFound, "")
	assert.Equal(t, notFound, status(), "deleted")

	// No clear answer is no.
	w.answers(at, http.StatusUnauthorized, "")
	assert.Equal(t, outOfOrder, status())
	w.answers(at, ok, "<html>")
	assert.Equal(t, outOfOrder, status())
	w.answers(at, ok, `{"id":"someone else","userGroups":[{"name":"games"}]}`)
	assert.Equal(t, outOfOrder, status())
}

func TestWithoutCredentialsForPocketIDNoAppGetsAPersonsToken(t *testing.T) {
	w := newWorld(t, "POCKET_ID_CLIENT_SECRET")
	me := someone("games")
	w.connectsSteam(me)
	w.inPocketID(me, false, "games")
	status, _ := w.ask("games", steamOf(me))
	assert.Equal(t, outOfOrder, status)
}

func TestWhenPocketIDGivesNoTokenNoAppGetsAPersonsToken(t *testing.T) {
	w := newWorld(t)
	w.answers(pocketIDToken, http.StatusUnauthorized, "")
	me := someone("games")
	w.connectsSteam(me)
	w.inPocketID(me, false, "games")
	status, _ := w.ask("games", steamOf(me))
	assert.Equal(t, outOfOrder, status)
}

func TestDisconnectedMeansNoToken(t *testing.T) {
	w := newWorld(t)
	me := someone("games")
	w.inPocketID(me, false, "games")
	w.connectsSteam(me)
	assert.Equal(t, steamID, w.gets("games", steamOf(me)))
	assert.True(t, w.disconnects(me, "/personal/steam").Cancelled)
	status, _ := w.ask("games", steamOf(me))
	assert.Equal(t, notFound, status)
}

func TestWhoLeavesTheLastAppIsDisconnected(t *testing.T) {
	w := newWorld(t)
	stays, leaves, unclear := someone("games"), someone(""), someone("games")
	for _, p := range []person{stays, leaves, unclear} {
		w.connectsSteam(p)
	}
	w.connects(someone("factory_admin"), "/platform/github", githubToken, lasting)
	w.inPocketID(stays, false, "games")
	w.inPocketID(leaves, false, "polls")

	ctx, stop := context.WithCancel(t.Context())
	var watching sync.WaitGroup
	watching.Go(func() { w.app.DisconnectLeavers(ctx, time.Millisecond) })
	left := func() []string {
		rows, err := testDB.Query(t.Context(), `
			SELECT COALESCE(person_id, 'platform') FROM connections.accounts`)
		require.NoError(t, err)
		people, err := pgx.CollectRows(rows, pgx.RowTo[string])
		require.NoError(t, err)
		return people
	}
	require.Eventually(t, func() bool { return len(left()) == 3 },
		5*time.Second, 10*time.Millisecond)
	stop()
	watching.Wait()
	// Pocket ID gave no clear answer about one of them.
	assert.ElementsMatch(t, []string{stays.id, unclear.id, "platform"}, left())
}

func TestATokenIsRenewedOnceAndTheRestStaysHere(t *testing.T) {
	w := newWorld(t)
	admin := someone("factory_admin")
	w.connects(admin, "/platform/github", githubToken, endingSoon)
	w.internet.Answers[githubToken] = func(r connectionstest.Request) (int, string) {
		assert.Contains(t, r.Sent, "refresh_token=renew-1")
		return ok, renewed
	}
	var all sync.WaitGroup
	for range 4 {
		all.Go(func() {
			status, body := w.ask("factory", "/platform/github/token")
			assert.Equal(t, ok, status)
			assert.Contains(t, body, `"new"`)
			assert.NotContains(t, body, "renew-")
		})
	}
	all.Wait()
	assert.Len(t, w.asked(githubToken), 2, "signing in, and one renewal")
}

func TestWhenATokenCannotBeRenewed(t *testing.T) {
	left := func() int {
		var n int
		require.NoError(t, testDB.QueryRow(context.Background(),
			"SELECT count(*) FROM connections.accounts").Scan(&n))
		return n
	}
	for name, tt := range map[string]struct {
		first        string
		status       int
		body         string
		want, remain int
	}{
		"withdrawn there": {
			endingSoon, http.StatusBadRequest, `{"error":"invalid_grant"}`, notFound, 0,
		},
		"out of order": {endingSoon, http.StatusBadGateway, "", outOfOrder, 1},
		"our own mistake": {
			endingSoon, http.StatusUnauthorized, `{"error":"invalid_client"}`,
			outOfOrder, 1,
		},
		"nothing to renew it with": {
			`{"access_token":"old","expires_in":30}`, ok, renewed, notFound, 0,
		},
	} {
		w := newWorld(t)
		admin := someone("factory_admin")
		w.connects(admin, "/platform/github", githubToken, tt.first)
		w.answers(githubToken, tt.status, tt.body)
		status, body := w.ask("factory", "/platform/github/token")
		assert.Equal(t, tt.want, status, name)
		assert.NotContains(t, body, "old", name)
		assert.Equal(t, tt.remain, left(), name)
	}
}

func TestAnAccountWithTooFewRightsHasToBeConnectedAgain(t *testing.T) {
	w := newWorld(t)
	admin := someone("factory_admin")
	w.connects(admin, "/platform/github", githubToken, lasting)
	_, err := testDB.Exec(context.Background(),
		"UPDATE connections.accounts SET scopes = 'repo'")
	require.NoError(t, err)
	assert.Nil(t, w.sees(admin, "/platform")["github"].ConnectedAt)
	status, _ := w.ask("factory", "/platform/github/token")
	assert.Equal(t, notFound, status)
}

// Tokens sealed with another key can't be read, but can be thrown away.
func TestAnotherKey(t *testing.T) {
	w := newWorld(t)
	admin := someone("factory_admin")
	w.connects(admin, "/platform/github", githubToken, lasting)
	_, err := testDB.Exec(context.Background(),
		"UPDATE connections.accounts SET access_token = 'x'")
	require.NoError(t, err)
	status, body := w.ask("factory", "/platform/github/token")
	assert.Equal(t, http.StatusInternalServerError, status)
	assert.NotContains(t, body, "decrypt")
	assert.False(t, w.disconnects(admin, "/platform/github").Cancelled)
}

func TestAnAppListsPeopleConnectedToItsSite(t *testing.T) {
	w := newWorld(t)
	me, gone := someone("games"), someone("games")
	w.connectsSteam(me)
	w.connectsSteam(gone)
	w.inPocketID(me, false, "games")
	w.inPocketID(gone, false, "polls")
	w.connects(someone("factory_admin"), "/platform/github", githubToken, lasting)

	status, body := w.ask("games", "/people/steam")
	assert.Equal(t, ok, status)
	assert.Contains(t, body, me.id)
	assert.NotContains(t, body, gone.id)

	w.inPocketID(me, false, "polls")
	status, body = w.ask("games", "/people/steam")
	assert.Equal(t, ok, status)
	assert.NotContains(t, body, me.id)

	status, _ = w.ask("learningpaths", "/people/steam")
	assert.Equal(t, refused, status)
	status, _ = w.ask("games", "/people/github")
	assert.Equal(t, refused, status)
}

func TestPeopleWhenPocketIDDoesNotAnswer(t *testing.T) {
	w := newWorld(t)
	me := someone("games")
	w.connectsSteam(me)
	w.answers("GET pocket-id/api/admin/users/"+me.id, http.StatusInternalServerError, "")
	status, _ := w.ask("games", "/people/steam")
	assert.Equal(t, outOfOrder, status)
}
