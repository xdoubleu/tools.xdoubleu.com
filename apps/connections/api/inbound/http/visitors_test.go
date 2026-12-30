package http_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const lasting = `{"access_token":"token-1","token_type":"bearer"}`

func TestWhoMayDoWhat(t *testing.T) {
	const (
		steam   = "/personal/steam"
		todoist = "/personal/todoist"
		github  = "/platform/github"
	)
	w := newWorld(t)
	for name, tt := range map[string]struct {
		who                                               person
		personal, steam, todoist, platform, github, other int
	}{
		"nobody": {
			person{"", "games,connections_admin"},
			unknown, unknown, unknown, unknown, unknown, unknown,
		},
		"without any app": {
			someone(""), refused, refused, refused, refused, refused, refused,
		},
		"with an app that needs no connection": {
			someone("polls"), refused, refused, refused, refused, refused, refused,
		},
		"with Games": {
			someone("games"), ok, ok, refused, refused, refused, notFound,
		},
		"with Learning paths": {
			someone("polls,learningpaths"), ok, refused, ok, refused, refused, notFound,
		},
		// Using the factory is not managing its accounts.
		"with the factory": {
			someone("factory"), ok, refused, refused, refused, refused, notFound,
		},
		"who manages the factory": {
			someone("factory,connections_admin"), ok, refused, refused, ok, ok, notFound,
		},
		// Who manages an app may also use it, so one group does the same as both.
		"who has only the group of who manages it": {
			someone("connections_admin"), ok, refused, refused, ok, ok, notFound,
		},
	} {
		t.Run(name, func(t *testing.T) {
			status := func(method, path string) int {
				got, _ := w.send(tt.who, method, path, "")
				return got
			}
			assert.Equal(t, tt.personal, status(http.MethodGet, "/personal"))
			assert.Equal(t, tt.platform, status(http.MethodGet, "/platform"))
			assert.Equal(t, tt.other, status(http.MethodPost, "/personal/github/sign-in"))
			for path, want := range map[string]int{
				steam: tt.steam, todoist: tt.todoist, github: tt.github,
			} {
				assert.Equal(t, want, status(http.MethodPost, path+"/sign-in"), path)
				finish, disconnect := want, want
				if want == ok {
					// Let in, but there is nothing to finish or to disconnect.
					finish, disconnect = invalid, notFound
				}
				assert.Equal(t, finish, w.finishes(tt.who, path, nil), path)
				assert.Equal(t, disconnect, status(http.MethodDelete, path), path)
			}
		})
	}
	got, _ := w.send(
		someone("connections_admin"), http.MethodPost, "/platform/todoist/sign-in", "",
	)
	assert.Equal(t, notFound, got)
	assert.Empty(t, w.internet.Asked)
}

func TestSomeoneSeesOnlyTheirOwn(t *testing.T) {
	w := newWorld(t)
	me, other := someone("games,learningpaths"), someone("learningpaths")
	w.connects(me, "/personal/todoist", todoistToken, lasting)

	mine := w.sees(me, "/personal")
	assert.Len(t, mine, 2)
	assert.NotNil(t, mine["todoist"].ConnectedAt)
	assert.Nil(t, mine["steam"].ConnectedAt)

	theirs := w.sees(other, "/personal")
	assert.Len(t, theirs, 1)
	assert.Nil(t, theirs["todoist"].ConnectedAt)
	status, _ := w.send(other, http.MethodDelete, "/personal/todoist", "")
	assert.Equal(t, notFound, status)
	assert.NotNil(t, w.sees(me, "/personal")["todoist"].ConnectedAt)

	_, body := w.send(me, http.MethodGet, "/personal", "")
	assert.NotContains(t, body, "token-1")
}

func TestWhereSomeoneSignsIn(t *testing.T) {
	w := newWorld(t)
	me, admin := someone("learningpaths"), someone("connections_admin")
	for path, want := range map[string]struct {
		who                   person
		at, app, back, scopes string
	}{
		"/personal/todoist": {
			me, "app.todoist.com", "todoist-id", "/callback/todoist",
			"data:read_write,data:delete,project:delete",
		},
		"/platform/github": {
			admin, "github.com", "github-id", "/callback/github",
			"repo security_events read:project",
		},
		"/platform/sentry": {
			admin, "sentry.io", "sentry-id", "/callback/sentry",
			"org:read project:read event:read event:write",
		},
	} {
		to, _ := w.starts(want.who, path)
		assert.Equal(t, want.at, to.Host)
		assert.Equal(t, want.app, to.Query().Get("client_id"))
		assert.Equal(t, want.scopes, to.Query().Get("scope"))
		assert.Equal(t,
			"https://connections.xdoubleu.com"+want.back, to.Query().Get("redirect_uri"))
	}
}

func TestAnAnswerCountsOnceAndOnlyForWhoStarted(t *testing.T) {
	const path = "/personal/todoist"
	w := newWorld(t)
	w.answers(todoistToken, ok, lasting)
	me, other := someone("games,learningpaths"), someone("learningpaths")
	with := func(state string) url.Values {
		return url.Values{"state": {state}, "code": {"c"}}
	}

	assert.Equal(t, invalid, w.finishes(me, path, with("")))
	assert.Equal(t, invalid, w.finishes(me, path, with("made up")))
	_, state := w.starts(me, path)
	assert.Equal(t, invalid, w.finishes(other, path, with(state)))
	assert.Equal(t, invalid, w.finishes(me, path, with(state)), "used up")
	_, state = w.starts(me, "/personal/steam")
	assert.Equal(t, invalid, w.finishes(me, path, with(state)), "of another service")
	// Whoever says no comes back without a code.
	_, state = w.starts(me, path)
	assert.Equal(t, invalid, w.finishes(me, path,
		url.Values{"state": {state}, "error": {"access_denied"}}))
	assert.Empty(t, w.asked(todoistToken))

	_, state = w.starts(me, path)
	assert.Equal(t, noContent, w.finishes(me, path, with(state)))
	assert.Equal(t, invalid, w.finishes(me, path, with(state)), "used")

	w.answers(todoistToken, http.StatusBadRequest, `{"error":"invalid_grant"}`)
	_, state = w.starts(other, path)
	assert.Equal(t, invalid, w.finishes(other, path, with(state)))
	status, _ := w.send(me, http.MethodPut, path, `{"query":"%zz"}`)
	assert.Equal(t, invalid, status)
}

func TestTokensAreSealed(t *testing.T) {
	w := newWorld(t)
	w.connects(someone("learningpaths"), "/personal/todoist", todoistToken,
		`{"access_token":"secret-a","refresh_token":"secret-r","expires_in":3600}`)
	var row string
	require.NoError(t, testDB.QueryRow(context.Background(), `
		SELECT concat(
			encode(access_token, 'escape'), encode(refresh_token, 'escape'),
			accounts::text
		) FROM connections.accounts`).Scan(&row))
	assert.NotContains(t, row, "secret-")
}

func TestTheDatabaseKeepsPlatformAndPeopleApart(t *testing.T) {
	newWorld(t)
	for site, person := range map[string]*string{"github": new("u1"), "steam": nil} {
		_, err := testDB.Exec(context.Background(), `
			INSERT INTO connections.accounts (
				site, person_id, access_token, scopes, connected_by
			) VALUES ($1, $2, '', '', '')`, site, person)
		require.ErrorContains(t, err, "check constraint")
	}
}

func TestAServiceThatIsNotSetUp(t *testing.T) {
	w := newWorld(t, "GITHUB_CLIENT_SECRET")
	admin := someone("connections_admin")
	seen := w.sees(admin, "/platform")
	assert.False(t, seen["github"].SetUp)
	assert.True(t, seen["sentry"].SetUp)
	status, _ := w.send(admin, http.MethodPost, "/platform/github/sign-in", "")
	assert.Equal(t, http.StatusConflict, status)
	assert.Equal(t, http.StatusConflict, w.finishes(admin, "/platform/github", nil))
	status, _ = w.ask("factory", "/platform/github/token")
	assert.Equal(t, notFound, status)
}

func TestDisconnectingCountsRightAwayAndCancelsAtTheService(t *testing.T) {
	const (
		cancelTodoist = "POST api.todoist.com/api/v1/revoke"
		cancelGitHub  = "DELETE api.github.com/applications/github-id/token"
	)
	me, admin := someone("learningpaths"), someone("connections_admin")
	for name, tt := range map[string]struct {
		who              person
		path, token, app string
		cancel, sent     string
		status           int
		cancelled        bool
	}{
		"Todoist": {
			me, "/personal/todoist", todoistToken, "todoist-id", cancelTodoist,
			`{"token":"token-1","token_type_hint":"access_token"}`, ok, true,
		},
		"GitHub": {
			admin, "/platform/github", githubToken, "github-id", cancelGitHub,
			`{"access_token":"token-1"}`, noContent, true,
		},
		"GitHub is down": {
			admin, "/platform/github", githubToken, "github-id", cancelGitHub,
			`{"access_token":"token-1"}`, http.StatusBadGateway, false,
		},
		"Sentry can't": {
			admin, "/platform/sentry", sentryToken, "", "", "", 0, false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.inPocketID(me, false, "learningpaths")
			w.connects(tt.who, tt.path, tt.token, lasting)
			w.answers(tt.cancel, tt.status, "")
			assert.Equal(t, tt.cancelled, w.disconnects(tt.who, tt.path).Cancelled)

			var left int
			require.NoError(t, testDB.QueryRow(context.Background(),
				"SELECT count(*) FROM connections.accounts").Scan(&left))
			assert.Zero(t, left)
			if tt.cancel == "" {
				return
			}
			asked := w.asked(tt.cancel)
			require.Len(t, asked, 1)
			assert.JSONEq(t, tt.sent, asked[0].Sent)
			app, _, _ := asked[0].BasicAuth()
			assert.Equal(t, tt.app, app)
		})
	}
}
