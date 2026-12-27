package polls

import (
	"time"

	connectv2 "connectrpc.com/connect/v2"
	"golang.org/x/time/rate"

	"tools.xdoubleu.com/apps/polls/api/inbound/rpc"
	"tools.xdoubleu.com/gen/polls/v1/pollsv1connect"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/middleware"
)

const (
	publicRPS      rate.Limit = 2
	publicBurst               = 20
	publicSweep               = time.Minute
	publicIdleDrop            = 3 * time.Minute
)

func (a *Polls) Routes(_ string, r *gate.Router) {
	r.Users().Connect(func(s *connectv2.Server) {
		pollsv1connect.RegisterPollsServiceHandler(
			s, rpc.NewHandler(a.services.Polls),
		)
	})

	// The public RPCs take no auth: the share token authorizes. One limiter,
	// per client IP, covers all of them.
	limit := middleware.RateLimit(publicRPS, publicBurst, publicSweep, publicIdleDrop)
	r.Public("the link holds a secret").With(limit).Connect(func(s *connectv2.Server) {
		pollsv1connect.RegisterPublicPollsServiceHandler(
			s, rpc.NewPublicHandler(a.services.Polls),
		)
	})
}
