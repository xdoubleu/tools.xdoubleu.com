package service

import (
	"context"
	"net/http"
	"strings"

	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/domain"
)

const (
	userHeader   = "X-User-Id"
	groupsHeader = "X-User-Groups"
	// The gateway sends it only once Pocket ID has verified the address.
	emailHeader = "X-User-Email"
)

// Visitor reads who sends a request from what the gateway says. Only the page
// server reaches the API, and only the gateway reaches the page server.
type Visitor struct{}

// TemplateAccess puts the visitor on the context, or answers that there is none.
func (Visitor) TemplateAccess(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(userHeader)
		if id == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		//nolint:exhaustruct // the gateway says no more than this
		user := domain.User{
			ID:        id,
			Email:     r.Header.Get(emailHeader),
			Role:      domain.RoleUser,
			AppAccess: access.Held(strings.Split(r.Header.Get(groupsHeader), ",")),
		}
		next(w, r.WithContext(
			context.WithValue(r.Context(), constants.UserContextKey, user),
		))
	}
}
