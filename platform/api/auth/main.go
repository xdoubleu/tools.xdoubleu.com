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
	GetAllUsers(ctx context.Context) ([]domain.User, error)
	SignOut(
		ctx context.Context,
		accessToken string,
		secure bool,
	) (*http.Cookie, *http.Cookie, error)
}
