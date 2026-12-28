package gate_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/gen/trains/v1/trainsv1connect"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/gate"
)

// signedInAs signs every request in as one user, or as nobody.
type signedInAs struct{ user *domain.User }

func (s signedInAs) TemplateAccess(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.user == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r.WithContext(
			context.WithValue(r.Context(), constants.UserContextKey, *s.user),
		))
	}
}

func person(role domain.Role, apps ...string) *domain.User {
	//nolint:exhaustruct // only role and access matter to the gate
	return &domain.User{ID: "someone", Role: role, AppAccess: apps}
}

func booksGroups() access.Groups {
	return access.Groups{
		Users: "books", Admins: "books_admin", Needs: nil, Connections: nil,
		Sends: nil, Through: nil,
	}
}

func ok(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

func get(mux http.Handler, method, path string) int {
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec.Code
}

func TestWhoGetsIn(t *testing.T) {
	const (
		in      = http.StatusOK
		refused = http.StatusForbidden
		unknown = http.StatusUnauthorized
	)
	for name, tt := range map[string]struct {
		user *domain.User
		// The answers on a forgotten route, and one for users, for anyone signed in
		// and for everyone.
		forgotten, users, signedIn, public int
	}{
		"nobody":          {nil, unknown, unknown, unknown, in},
		"admin":           {person(domain.RoleAdmin), in, in, in, in},
		"user of the app": {person(domain.RoleUser, "books"), refused, in, in, in},
		"user of another": {person(domain.RoleUser, "food"), refused, refused, in, in},
		"its admin group": {person(domain.RoleUser, "books_admin"), in, refused, in, in},
		"another's admin": {person(domain.RoleUser, "food_admin"), refused, refused, in, in},
		"an app": {
			person(domain.RoleService, "books_admin"), refused, refused, in, in,
		},
		"agent as admin": {
			person(domain.RoleAgent, "books_admin"), refused, refused, refused, in,
		},
		"agent with access": {
			person(domain.RoleAgent, "books"), refused, refused, refused, in,
		},
	} {
		t.Run(name, func(t *testing.T) {
			mux := http.NewServeMux()
			r := gate.New(
				mux, logging.NewNopLogger(), signedInAs{tt.user}, booksGroups(),
			)
			r.HandleFunc("GET /forgotten", ok)
			r.Users().HandleFunc("GET /users", ok)
			r.SignedIn("why").HandleFunc("GET /signed-in", ok)
			r.Public("why").HandleFunc("GET /public", ok)

			assert.Equal(t, tt.forgotten, get(mux, http.MethodGet, "/forgotten"))
			assert.Equal(t, tt.users, get(mux, http.MethodGet, "/users"))
			assert.Equal(t, tt.signedIn, get(mux, http.MethodGet, "/signed-in"))
			assert.Equal(t, tt.public, get(mux, http.MethodGet, "/public"))
		})
	}
}

func TestAnAppWithoutGroupsIsClosed(t *testing.T) {
	mux := http.NewServeMux()
	r := gate.New(
		mux, logging.NewNopLogger(), signedInAs{person(domain.RoleAdmin)},
		access.Of("not in apps.json"),
	)
	r.HandleFunc("GET /forgotten", ok)
	r.Users().HandleFunc("GET /users", ok)

	assert.Equal(t, http.StatusForbidden, get(mux, http.MethodGet, "/forgotten"))
	assert.Equal(t, http.StatusForbidden, get(mux, http.MethodGet, "/users"))
	assert.Equal(t, []gate.Route{
		{Pattern: "GET /forgotten", Open: "nobody"},
		{Pattern: "GET /users", Open: "nobody"},
	}, r.Routes())
}

func TestConnectIsForAdminsExceptWhatIsNamed(t *testing.T) {
	const listed = trainsv1connect.TrainServiceSearchStationsProcedure
	const other = trainsv1connect.TrainServiceListSavedCommutesProcedure
	mux := http.NewServeMux()
	r := gate.New(
		mux, logging.NewNopLogger(),
		signedInAs{person(domain.RoleUser, "books")}, booksGroups(),
	)
	r.Connect(func(s *connect.Server) {
		trainsv1connect.RegisterTrainServiceHandler(
			s, trainsv1connect.UnimplementedTrainServiceHandler{},
		)
	}, listed)

	assert.Contains(t, r.Routes(), gate.Route{Pattern: "POST " + listed, Open: "books"})
	assert.Contains(t, r.Routes(),
		gate.Route{Pattern: "POST " + other, Open: "books_admin"})
	// Past the gate, a request without a content type is refused as such.
	assert.Equal(t, http.StatusUnsupportedMediaType, get(mux, http.MethodPost, listed))
	assert.Equal(t, http.StatusForbidden, get(mux, http.MethodPost, other))
}

func TestMiddlewareRunsBehindTheGate(t *testing.T) {
	ran := 0
	count := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ran++
			next.ServeHTTP(w, r)
		})
	}
	mux := http.NewServeMux()
	r := gate.New(mux, logging.NewNopLogger(), signedInAs{nil}, booksGroups()).
		With(count)
	r.HandleFunc("GET /closed", ok)
	r.Public("why").HandleFunc("GET /open", ok)

	assert.Equal(t, http.StatusUnauthorized, get(mux, http.MethodGet, "/closed"))
	assert.Zero(t, ran)
	assert.Equal(t, http.StatusOK, get(mux, http.MethodGet, "/open"))
	assert.Equal(t, 1, ran)
}

// Family has no group of its own: the apps that need it open it.
func TestAnAppOpensThroughTheOnesThatNeedIt(t *testing.T) {
	groups := access.Groups{
		Users: "", Admins: "", Needs: nil, Connections: nil, Sends: nil,
		Through: []string{"food", "movies"},
	}
	for want, user := range map[int]*domain.User{
		http.StatusOK:           person(domain.RoleUser, "books", "movies"),
		http.StatusForbidden:    person(domain.RoleUser, "books", ""),
		http.StatusUnauthorized: nil,
	} {
		mux := http.NewServeMux()
		r := gate.New(mux, logging.NewNopLogger(), signedInAs{user}, groups)
		r.Users().HandleFunc("GET /", ok)
		assert.Equal(t, want, get(mux, http.MethodGet, "/"))
		assert.Equal(t, "food or movies", r.Routes()[0].Open)
	}
}
