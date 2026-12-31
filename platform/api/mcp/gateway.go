package mcp

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
)

// GatewayPath is where the gateway brings what arrives at mcp.xdoubleu.com. From
// outside the server, /api comes before it.
const GatewayPath = "/gateway/mcp"

const minGatewayKeyLength = 32

// People knows which user belongs to a Pocket ID account.
type People interface {
	UserFor(ctx context.Context, subject string) (string, error)
}

// GatewayRoute lets a program act for the person the gateway names, within what that
// person allowed it. The gateway has checked the program's token; key proves that the
// request comes from there. Without a key nothing gets in.
func GatewayRoute(key string, people People, inner http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !gatewayKeyMatches(key, r.Header.Get("X-Gateway-Key")) {
			http.Error(w, "only through the gateway", http.StatusForbidden)
			return
		}
		userID, err := people.UserFor(r.Context(), r.Header.Get("X-User-Id"))
		if errors.Is(err, pocketid.ErrNotLinked) {
			http.Error(w, "this Pocket ID account isn't linked", http.StatusForbidden)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		inner.ServeHTTP(w, gatewayAgentRequest(r, userID))
	})
}

// GatewayAgentRoute is GatewayRoute for an app whose users have Pocket ID's own
// IDs, as the standalone apps do: no account link stands in between. key is the
// app's own gateway key, so another app's key opens nothing here.
func GatewayAgentRoute(key string, inner http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !gatewayKeyMatches(key, r.Header.Get("X-Gateway-Key")) {
			http.Error(w, "only through the gateway", http.StatusForbidden)
			return
		}
		userID := r.Header.Get("X-User-Id")
		if userID == "" {
			http.Error(w, "unknown user", http.StatusForbidden)
			return
		}
		inner.ServeHTTP(w, gatewayAgentRequest(r, userID))
	})
}

func gatewayKeyMatches(key, got string) bool {
	return len(key) >= minGatewayKeyLength &&
		subtle.ConstantTimeCompare([]byte(got), []byte(key)) == 1
}

// gatewayAgentRequest puts the agent acting for userID on r, with only the
// apps and rights the person's groups and the program's scopes allow.
func gatewayAgentRequest(r *http.Request, userID string) *http.Request {
	rights := access.ForProgram(
		strings.Split(r.Header.Get("X-User-Groups"), ","),
		strings.Fields(r.Header.Get("X-User-Scopes")),
	)
	//nolint:exhaustruct // the gateway says no more than this
	ctx := context.WithValue(r.Context(), constants.UserContextKey, domain.User{
		ID: userID,
		// An agent never gets more than the apps named here, whoever it acts for.
		Role:        domain.RoleAgent,
		PrincipalID: userID,
		AppAccess:   rights.Read,
		WriteAccess: rights.Write,
	})
	ctx = context.WithValue(ctx, constants.AuthChannelContextKey, constants.ChannelMCP)
	return r.WithContext(ctx)
}
