package polls

import (
	"net/http"
	"time"

	"golang.org/x/time/rate"

	pollshttp "tools.xdoubleu.com/apps/polls/api/inbound/http"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/middleware"
	"tools.xdoubleu.com/platform/api/rest"
)

const (
	publicRPS      rate.Limit = 2
	publicBurst               = 20
	publicSweep               = time.Minute
	publicIdleDrop            = 3 * time.Minute
)

func (a *Polls) Routes(_ string, r *gate.Router) { a.api(r) }

// Describe returns the OpenAPI description of the routes.
func (a *Polls) Describe() ([]byte, error) {
	return a.api(gate.New(
		http.NewServeMux(), a.Logger, a.SignIn(), access.Of(a.GetName()),
	)).Describe()
}

// api adds the routes to r and returns their description.
func (a *Polls) api(r *gate.Router) *rest.API {
	handler := pollshttp.New(a.services.Polls, a.Logger)
	api := rest.New("Polls")
	handler.Owned(api.On(r.Users()))

	// One limiter, per client IP, covers everything without sign-in.
	limit := middleware.RateLimit(publicRPS, publicBurst, publicSweep, publicIdleDrop)
	handler.Shared(api.On(r.Public("the link holds a secret").With(limit)))
	return api
}
