// Package gate stands in front of every app. An app adds its routes to a
// Router, never to the server itself, so it can't leave out who may use them.
package gate

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"

	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/domain"
)

// SignIn finds out who sends a request.
type SignIn interface {
	// TemplateAccess answers a request without a valid session itself, and puts
	// the user on the context of any other.
	TemplateAccess(next http.HandlerFunc) http.HandlerFunc
}

// audience is who may use a route. The zero value lets in the fewest people.
type audience int

const (
	admins audience = iota
	users
	signedIn
	public
)

// Route is one address and who may use it.
type Route struct {
	Pattern string
	// Open names the group that gets in, or says who else does.
	Open string
}

// Router takes the routes of one app. They are for the app's admins, unless
// they are added through Users, SignedIn or Public.
type Router struct {
	mux    *http.ServeMux
	logger *slog.Logger
	signIn SignIn
	groups access.Groups
	routes *[]Route

	open audience
	why  string
	wrap func(http.Handler) http.Handler
}

// New returns the router for the app that groups open.
func New(
	mux *http.ServeMux, logger *slog.Logger, signIn SignIn, groups access.Groups,
) *Router {
	return &Router{
		mux: mux, logger: logger, signIn: signIn, groups: groups,
		routes: &[]Route{}, open: admins, why: "", wrap: nil,
	}
}

// Users opens routes to everyone who has the app, or one that needs it.
func (r *Router) Users() *Router { return r.opened(users, "") }

// SignedIn opens routes to everyone with an account, also without the app.
func (r *Router) SignedIn(why string) *Router { return r.opened(signedIn, why) }

// Public opens routes to everyone. The handler itself checks what why says.
func (r *Router) Public(why string) *Router { return r.opened(public, why) }

// With puts middleware in front of the handlers, behind the gate.
func (r *Router) With(wrap func(http.Handler) http.Handler) *Router {
	next := *r
	next.wrap = wrap
	return &next
}

func (r *Router) opened(to audience, why string) *Router {
	next := *r
	next.open, next.why = to, why
	return &next
}

// Handle adds a route.
func (r *Router) Handle(pattern string, handler http.Handler) {
	if r.wrap != nil {
		handler = r.wrap(handler)
	}
	*r.routes = append(*r.routes, Route{Pattern: pattern, Open: r.describe()})
	r.mux.Handle(pattern, r.guard(handler))
}

// HandleFunc adds a route.
func (r *Router) HandleFunc(pattern string, handler http.HandlerFunc) {
	r.Handle(pattern, handler)
}

// Connect adds the procedures of the services in register. forUsers opens single
// procedures of a service that is for admins.
func (r *Router) Connect(register func(*connect.Server), forUsers ...string) {
	exceptions := make(map[string]bool, len(forUsers))
	for _, procedure := range forUsers {
		exceptions["POST "+procedure] = true
	}
	app.MountConnect(
		procedures{router: r, forUsers: exceptions}, r.logger, nil, register,
	)
}

type procedures struct {
	router   *Router
	forUsers map[string]bool
}

func (p procedures) Handle(pattern string, handler http.Handler) {
	router := p.router
	if router.open == admins && p.forUsers[pattern] {
		router = router.Users()
	}
	router.Handle(pattern, handler)
}

// Routes lists what was added so far.
func (r *Router) Routes() []Route { return *r.routes }

func (r *Router) describe() string {
	switch r.open {
	case users:
		return orNobody(strings.Join(r.userGroups(), " or "))
	case signedIn:
		return "signed in: " + r.why
	case public:
		return "public: " + r.why
	case admins:
	}
	return orNobody(r.groups.Admins)
}

// userGroups are the groups that open the app: its own, and those of the apps
// that need it.
func (r *Router) userGroups() []string {
	groups := slices.Concat([]string{r.groups.Users}, r.groups.Through)
	return slices.DeleteFunc(groups, func(g string) bool { return g == "" })
}

func orNobody(group string) string {
	if group == "" {
		return "nobody"
	}
	return group
}

func (r *Router) guard(next http.Handler) http.Handler {
	if r.open == public {
		return next
	}
	return r.signIn.TemplateAccess(func(w http.ResponseWriter, req *http.Request) {
		user, ok := req.Context().Value(constants.UserContextKey).(domain.User)
		if !ok || !r.admits(user) {
			// Not a redirect: fetch would follow it without a word.
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, req)
	})
}

func (r *Router) admits(user domain.User) bool {
	// Agents reach apps through MCP only, where their grant says how far.
	if user.Role == domain.RoleAgent {
		return false
	}
	switch r.open {
	case signedIn, public:
		return true
	case users:
		return slices.ContainsFunc(r.userGroups(), user.CanUse)
	case admins:
	}
	return user.CanManage(r.groups.Admins)
}
