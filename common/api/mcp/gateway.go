package mcp

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"

	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
)

// GatewayPath is where the gateway brings what arrives at mcp.xdoubleu.com. From
// outside the server, /api comes before it.
const GatewayPath = "/gateway/mcp"

const minGatewayKeyLength = 32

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
	groups := access.Held(strings.Split(r.Header.Get("X-User-Groups"), ","))
	rights := access.ForProgram(
		groups,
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
		Groups:      groups,
	})
	ctx = context.WithValue(ctx, constants.AuthChannelContextKey, constants.ChannelMCP)
	return r.WithContext(ctx)
}
