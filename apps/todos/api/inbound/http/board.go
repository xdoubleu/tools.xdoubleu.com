package http

import (
	"context"
	"net/http"

	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/platform/api/access"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/factoryboard"
)

// BoardHeader asks a Todos REST route to act on the system-owned Factory board.
const BoardHeader = "X-Todos-Board"

const boardFactory = "factory"

const boardOwnerContextKey = constants.UserContextKey + ":todos-board-owner"

// BoardOwner sends an admin's board request to the system-owned Factory board.
// Anyone else who sends the header is refused.
func BoardOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		board := r.Header.Get(BoardHeader)
		if board == "" {
			next.ServeHTTP(w, r)
			return
		}
		user := contexttools.GetValue[shareddomain.User](
			r.Context(), constants.UserContextKey,
		)
		if board != boardFactory || user == nil ||
			!user.CanManage(access.Of("todos").Admins) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		ctx := context.WithValue(
			r.Context(), boardOwnerContextKey, factoryboard.Owner,
		)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// boardOwner returns the system owner when the middleware marked the request.
func boardOwner(ctx context.Context) string {
	if owner := contexttools.GetValue[string](ctx, boardOwnerContextKey); owner != nil {
		return *owner
	}
	return ""
}

// visitor is who is signed in, even when the request acts on the board.
func visitor(ctx context.Context) string {
	return contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey).ID
}
