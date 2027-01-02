package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	family "tools.xdoubleu.com/apps/family/api"
	familyhttp "tools.xdoubleu.com/apps/family/api/inbound/http"
	"tools.xdoubleu.com/apps/family/api/internal/familytest"
	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/logging"
	"tools.xdoubleu.com/common/api/service"
)

//nolint:gochecknoglobals //needed for tests
var (
	testApp *family.Family
	testDB  postgres.DB
)

func TestMain(m *testing.M) {
	testApp, testDB = familytest.New()
	os.Exit(m.Run())
}

func router(mux *http.ServeMux, signIn gate.SignIn) *gate.Router {
	return gate.New(mux, logging.NewNopLogger(), signIn, access.Of("family"))
}

func serve(h http.Handler, r *http.Request) (int, string) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec.Code, rec.Body.String()
}

// person is a visitor, as the gateway describes them.
type person struct {
	id, email, groups string
	// app is the one to ask; nil is the shared test app.
	app *family.Family
}

func someone() person {
	id := uuid.NewString()
	return person{id: id, email: id + "@example.com", groups: "food", app: nil}
}

func (p person) send(t *testing.T, method, path, body string) (int, string) {
	t.Helper()
	mux := http.NewServeMux()
	app := testApp
	if p.app != nil {
		app = p.app
	}
	app.Routes("family", router(mux, service.Visitor{}))
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-User-Id", p.id)
	r.Header.Set("X-User-Email", p.email)
	r.Header.Set("X-User-Groups", p.groups)
	return serve(mux, r)
}

func (p person) does(t *testing.T, method, path string) {
	t.Helper()
	status, body := p.send(t, method, path, "")
	require.Equal(t, http.StatusNoContent, status, body)
}

func (p person) sees(t *testing.T) familyhttp.Overview {
	t.Helper()
	status, body := p.send(t, http.MethodGet, "/", "")
	require.Equal(t, http.StatusOK, status, body)
	var seen familyhttp.Overview
	require.NoError(t, json.Unmarshal([]byte(body), &seen))
	return seen
}

func (p person) invites(t *testing.T, email string) {
	t.Helper()
	status, body := p.send(t, http.MethodPost, "/invites", `{"email":"`+email+`"}`)
	require.Equal(t, http.StatusNoContent, status, body)
}

// joins has p invited by other, and accept.
func (p person) joins(t *testing.T, other person) {
	t.Helper()
	other.invites(t, p.email)
	for _, invite := range p.sees(t).Received {
		if invite.FromID == other.id {
			p.does(t, http.MethodPut, "/received/"+invite.ID.String()+"/accepted")
			return
		}
	}
	t.Fatal("no invite")
}

// food is an app that has shown its key.
type food struct{}

func (food) TemplateAccess(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		//nolint:exhaustruct // an app has no more than a name
		user := domain.User{ID: "food", Role: domain.RoleService}
		next(w, r.WithContext(
			context.WithValue(r.Context(), constants.UserContextKey, user),
		))
	}
}

func ask(userID string) (int, string) {
	mux := http.NewServeMux()
	testApp.RoutesForApps(router(mux, food{}))
	return serve(mux, httptest.NewRequest(
		http.MethodGet, "/people/"+userID+"/family", nil,
	))
}

// familyOf is what an app hears about p.
func familyOf(t *testing.T, p person) familyhttp.Family {
	t.Helper()
	status, body := ask(p.id)
	require.Equal(t, http.StatusOK, status, body)
	var answer familyhttp.Family
	require.NoError(t, json.Unmarshal([]byte(body), &answer))
	return answer
}
