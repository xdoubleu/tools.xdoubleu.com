package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	connections "tools.xdoubleu.com/apps/connections/api"
	connectionshttp "tools.xdoubleu.com/apps/connections/api/inbound/http"
	"tools.xdoubleu.com/apps/connections/api/internal/connectionstest"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/service"
)

const (
	ok         = http.StatusOK
	noContent  = http.StatusNoContent
	unknown    = http.StatusUnauthorized
	refused    = http.StatusForbidden
	notFound   = http.StatusNotFound
	invalid    = http.StatusUnprocessableEntity
	outOfOrder = http.StatusServiceUnavailable

	todoistToken  = "POST api.todoist.com/oauth/access_token"
	githubToken   = "POST github.com/login/oauth/access_token"
	sentryToken   = "POST sentry.io/oauth/token/"
	steamCheck    = "POST steamcommunity.com/openid/login"
	pocketIDToken = "POST pocket-id/api/oidc/token"
)

const pocketIDTokenAnswer = `{"access_token":"access-1","expires_in":3600}`

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

func TestMain(m *testing.M) {
	testDB = connectionstest.DB()
	os.Exit(m.Run())
}

// world is the app with an internet of its own, and no accounts yet.
type world struct {
	t        *testing.T
	app      *connections.Connections
	internet *connectionstest.Internet
}

func newWorld(t *testing.T, without ...string) world {
	t.Helper()
	_, err := testDB.Exec(context.Background(),
		"TRUNCATE connections.accounts, connections.channels")
	require.NoError(t, err)
	env := connectionstest.Env()
	for _, name := range without {
		delete(env, name)
	}
	//nolint:exhaustruct // nothing asked yet
	internet := &connectionstest.Internet{
		Answers: map[string]func(connectionstest.Request) (int, string){},
	}
	w := world{
		t: t, app: connectionstest.New(testDB, env, internet), internet: internet,
	}
	w.answers(pocketIDToken, ok, pocketIDTokenAnswer)
	return w
}

func (w world) answers(what string, status int, body string) {
	w.internet.Answers[what] = func(connectionstest.Request) (int, string) {
		return status, body
	}
}

// asked returns what was sent to one address.
func (w world) asked(what string) []connectionstest.Request {
	var found []connectionstest.Request
	for _, r := range w.internet.Asked {
		if r.Method+" "+r.URL.Host+r.URL.Path == what {
			found = append(found, r)
		}
	}
	return found
}

func router(mux *http.ServeMux, signIn gate.SignIn) *gate.Router {
	return gate.New(mux, logging.NewNopLogger(), signIn, access.Of("connections"))
}

func serve(h http.Handler, r *http.Request) (int, string) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec.Code, rec.Body.String()
}

// person is a visitor, as the gateway describes them.
type person struct{ id, groups string }

func someone(groups string) person { return person{uuid.NewString(), groups} }

func (w world) send(p person, method, path, body string) (int, string) {
	mux := http.NewServeMux()
	w.app.Routes("connections", router(mux, service.Visitor{}))
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-User-Id", p.id)
	r.Header.Set("X-User-Groups", p.groups)
	return serve(mux, r)
}

// starts returns where p is sent, and the state that has to come back.
func (w world) starts(p person, path string) (*url.URL, string) {
	w.t.Helper()
	status, body := w.send(p, http.MethodPost, path+"/sign-in", "")
	require.Equal(w.t, ok, status, body)
	var signIn connectionshttp.SignIn
	require.NoError(w.t, json.Unmarshal([]byte(body), &signIn))
	to, err := url.Parse(signIn.URL)
	require.NoError(w.t, err)
	state := to.Query().Get("state")
	if back, _ := url.Parse(to.Query().Get("openid.return_to")); state == "" {
		state = back.Query().Get("state")
	}
	require.NotEmpty(w.t, state)
	return to, state
}

func (w world) finishes(p person, path string, answer url.Values) int {
	w.t.Helper()
	body, err := json.Marshal(connectionshttp.Answer{Query: answer.Encode()})
	require.NoError(w.t, err)
	status, _ := w.send(p, http.MethodPut, path, string(body))
	return status
}

// connects has p sign in at a service that gives token.
func (w world) connects(p person, path, at, token string) {
	w.t.Helper()
	w.answers(at, ok, token)
	_, state := w.starts(p, path)
	require.Equal(w.t, noContent,
		w.finishes(p, path, url.Values{"state": {state}, "code": {"c"}}))
}

func (w world) disconnects(p person, path string) connectionshttp.Disconnected {
	w.t.Helper()
	status, body := w.send(p, http.MethodDelete, path, "")
	require.Equal(w.t, ok, status, body)
	var how connectionshttp.Disconnected
	require.NoError(w.t, json.Unmarshal([]byte(body), &how))
	return how
}

func (w world) sees(p person, path string) map[string]connectionshttp.Connection {
	w.t.Helper()
	status, body := w.send(p, http.MethodGet, path, "")
	require.Equal(w.t, ok, status, body)
	var list []connectionshttp.Connection
	require.NoError(w.t, json.Unmarshal([]byte(body), &list))
	seen := map[string]connectionshttp.Connection{}
	for _, connection := range list {
		seen[connection.Site] = connection
	}
	return seen
}

// asker is an app that has shown its key.
type asker string

func (a asker) TemplateAccess(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		//nolint:exhaustruct // an app has no more than a name
		user := domain.User{ID: string(a), Role: domain.RoleService}
		next(w, r.WithContext(
			context.WithValue(r.Context(), constants.UserContextKey, user),
		))
	}
}

func (w world) ask(app asker, path string) (int, string) {
	mux := http.NewServeMux()
	w.app.RoutesForApps(router(mux, app))
	return serve(mux, httptest.NewRequest(http.MethodGet, path, nil))
}

func (w world) askStatus(app asker, path string) int {
	status, _ := w.ask(app, path)
	return status
}

// gets is the token app gets, which has to work.
func (w world) gets(app asker, path string) string {
	w.t.Helper()
	status, body := w.ask(app, path)
	require.Equal(w.t, ok, status, body)
	var token connectionshttp.Token
	require.NoError(w.t, json.Unmarshal([]byte(body), &token))
	return token.Token
}

// inPocketID says in which groups p is now.
func (w world) inPocketID(p person, disabled bool, groups ...string) {
	type group struct {
		Name string `json:"name"`
	}
	list := []group{}
	for _, name := range groups {
		list = append(list, group{Name: name})
	}
	body, err := json.Marshal(map[string]any{
		"id": p.id, "disabled": disabled, "userGroups": list,
	})
	require.NoError(w.t, err)
	w.answers("GET pocket-id/api/admin/users/"+p.id, ok, string(body))
}
