package auth

import (
	"context"
	"net/http"

	"tools.xdoubleu.com/platform/api/domain"
)

type Service interface {
	Access(next http.HandlerFunc) http.HandlerFunc
	TemplateAccess(next http.HandlerFunc) http.HandlerFunc
	ManageAccess(appName string, next http.HandlerFunc) http.HandlerFunc
	AppAccess(appName string, next http.HandlerFunc) http.HandlerFunc
	// CanOpen reports whether userID may open appName now. It is for callers that
	// carry a link of their own instead of a session, such as a calendar.
	CanOpen(ctx context.Context, userID, appName string) (bool, error)
	GetAllUsers(ctx context.Context) ([]domain.User, error)
	SignOut(
		ctx context.Context,
		accessToken string,
		secure bool,
	) (*http.Cookie, *http.Cookie, error)
}
