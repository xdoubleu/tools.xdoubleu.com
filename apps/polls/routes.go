package polls

import (
	"net/http"
	"time"

	connectv2 "connectrpc.com/connect/v2"
	"golang.org/x/time/rate"

	"tools.xdoubleu.com/apps/polls/connect"
	"tools.xdoubleu.com/gen/polls/v1/pollsv1connect"
	iapp "tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/platform/middleware"
)

const (
	publicRPS      rate.Limit = 2
	publicBurst               = 20
	publicSweep               = time.Minute
	publicIdleDrop            = 3 * time.Minute
)

func (a *Polls) Routes(prefix string, mux *http.ServeMux) {
	iapp.MountConnect(
		mux,
		a.Logger,
		func(next http.HandlerFunc) http.HandlerFunc {
			return a.services.Auth.AppAccess(prefix, next)
		},
		func(s *connectv2.Server) {
			pollsv1connect.RegisterPollsServiceHandler(
				s, connect.NewHandler(a.services.Polls),
			)
		},
	)

	// The public RPCs take no auth: the share token authorizes. One limiter,
	// per client IP, covers all of them.
	limit := middleware.RateLimit(publicRPS, publicBurst, publicSweep, publicIdleDrop)
	iapp.MountConnect(
		mux,
		a.Logger,
		func(next http.HandlerFunc) http.HandlerFunc {
			return limit(next).ServeHTTP
		},
		func(s *connectv2.Server) {
			pollsv1connect.RegisterPublicPollsServiceHandler(
				s, connect.NewPublicHandler(a.services.Polls),
			)
		},
	)
}
