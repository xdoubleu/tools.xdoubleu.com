package local

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tools.xdoubleu.com/wardkeep/boardmcp"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
)

// Paths of the job-facing endpoints. The job's egress proxy reaches the MCP one,
// and only that, as /mcp (wardcase/vm).
const (
	mcpPath        = "/apps/mcp"
	tokenPath      = "/oauth/token" //nolint:gosec // a route, not a credential
	discoveryPath  = "/.well-known/oauth-authorization-server"
	bearerPrefix   = "Bearer "
	mcpServerName  = "wardkeep"
	mcpServerBuild = "local"
)

var errNoJob = errors.New("this tool is for a running job's account only")

type jobUserKey struct{}

// jobAuth maps a job's token to the board actor of its account. A job's account
// is scoped to its own task, so the service guard keeps it from moving tasks,
// Ready included.
type jobAuth struct{}

func (jobAuth) Actor(ctx context.Context, _ bool) (models.Actor, error) {
	user, ok := ctx.Value(jobUserKey{}).(uuid.UUID)
	if !ok {
		return models.Actor{}, errNoJob
	}
	return models.Actor{
		Kind: models.ActorAgent, ID: user.String(), Browser: false, Admin: false, Via: "",
	}, nil
}

// mcpRoutes serves what a job's board tools need: the OAuth discovery document
// and token endpoint the runner mints its token from, and the MCP endpoint behind
// that token.
func mcpRoutes(mux *http.ServeMux, svc *services.Services, accounts *JobAccounts) {
	//nolint:exhaustruct // only Name/Version identify the server
	srv := mcp.NewServer(&mcp.Implementation{
		Name: mcpServerName, Version: mcpServerBuild,
	}, nil)
	boardmcp.Register(
		srv, svc, jobAuth{}, mcpPresenter{p: presenter{labels: svc.Jobs}}, nil)
	stream := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		//nolint:exhaustruct // only Stateless is set
		&mcp.StreamableHTTPOptions{Stateless: true},
	)
	mux.HandleFunc("GET "+discoveryPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"token_endpoint": "http://" + r.Host + tokenPath})
	})
	mux.HandleFunc("POST "+tokenPath, func(w http.ResponseWriter, r *http.Request) {
		client, secret, ok := r.BasicAuth()
		if !ok || r.FormValue("grant_type") != "client_credentials" {
			http.Error(w, "invalid_request", http.StatusBadRequest)
			return
		}
		tok, life, ok := accounts.Mint(client, secret)
		if !ok {
			http.Error(w, "invalid_client", http.StatusUnauthorized)
			return
		}
		writeJSON(w, map[string]any{
			"access_token": tok, "token_type": "Bearer", "expires_in": int(life.Seconds()),
		})
	})
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		mux.Handle(method+" "+mcpPath, jobToken(accounts, stream))
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

// jobToken lets through a request holding a live job token, as that job's account.
func jobToken(accounts *JobAccounts, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		user, ok := accounts.UserOf(strings.TrimPrefix(auth, bearerPrefix))
		if !strings.HasPrefix(auth, bearerPrefix) || !ok {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), jobUserKey{}, user)))
	})
}
