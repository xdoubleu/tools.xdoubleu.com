package trains

import (
	"fmt"

	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	trainsmcp "tools.xdoubleu.com/apps/trains/api/inbound/mcp"
	"tools.xdoubleu.com/apps/trains/api/inbound/rpc"
	"tools.xdoubleu.com/gen/trains/v1/trainsv1connect"
	"tools.xdoubleu.com/platform/api/gate"
)

// Routes registers trains.v1.TrainService for the users of trains, plus the
// live-journey websocket at /trains/api/journeys/live.
func (a *Trains) Routes(prefix string, r *gate.Router) {
	r.Users().Connect(func(s *connectv2.Server) {
		trainsv1connect.RegisterTrainServiceHandler(
			s,
			rpc.NewHandler(a.Services),
		)
	})
	r.Users().HandleFunc(
		fmt.Sprintf("GET /%s/api/journeys/live", prefix),
		a.journeyWS.Handler(),
	)
}

// RegisterMCPTools exposes the trains read RPCs, which are public timetable
// data for any caller with trains access.
func (a *Trains) RegisterMCPTools(srv *mcp.Server) {
	trainsmcp.Register(srv, a.Services)
}
