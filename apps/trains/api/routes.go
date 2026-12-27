package trains

import (
	"fmt"
	"net/http"

	connectv2 "connectrpc.com/connect/v2"

	trainshttp "tools.xdoubleu.com/apps/trains/api/inbound/http"
	trainsmcp "tools.xdoubleu.com/apps/trains/api/inbound/mcp"
	"tools.xdoubleu.com/apps/trains/api/inbound/rpc"
	"tools.xdoubleu.com/gen/trains/v1/trainsv1connect"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
	"tools.xdoubleu.com/platform/api/rest"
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
func (a *Trains) RegisterMCPTools(t *mcptools.Tools) {
	trainsmcp.Register(t.Users(), a.Services)
}

// Standalone is Trains in a program of its own: only the plain HTTP API, without
// what the old server still serves.
type Standalone struct{ *Trains }

// Routes adds the plain HTTP API, for the users of trains.
func (s Standalone) Routes(_ string, r *gate.Router) { s.api(r) }

// Describe returns the OpenAPI description of the routes.
func (s Standalone) Describe() ([]byte, error) {
	return s.api(gate.New(
		http.NewServeMux(), s.Logger, s.SignIn(), access.Of(s.GetName()),
	)).Describe()
}

// api adds the routes to r and returns their description.
func (s Standalone) api(r *gate.Router) *rest.API {
	api := rest.New("Trains")
	trainshttp.New(s.Services, s.Logger).Register(api.On(r.Users()))
	return api
}
