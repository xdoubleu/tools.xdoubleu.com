package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/getsentry/sentry-go"

	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/kit/api/errortools"
	"tools.xdoubleu.com/platform/api/communication/httptools"
	"tools.xdoubleu.com/platform/api/domain"
)

// Access resolves the user like TemplateAccess, refreshing via the refresh
// cookie when the access token has expired.
func (service *LocalService) Access(next http.HandlerFunc) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := service.getCurrentUser(r)
		if user == nil {
			user = service.refreshTokens(w, r)
		}
		if user == nil {
			httptools.UnauthorizedResponse(w, r,
				errortools.NewUnauthorizedError(errors.New("no token in cookies")))
			return
		}

		r = r.WithContext(service.contextSetUser(r.Context(), *user))
		next.ServeHTTP(w, r)
	})
}

func (service *LocalService) TemplateAccess(
	next http.HandlerFunc,
) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := service.getCurrentUser(r)

		if user == nil {
			user = service.refreshTokens(w, r)
		}

		if user == nil {
			if service.SignInRenderer != nil {
				service.SignInRenderer(w, r, r.URL.RequestURI())
			}
			return
		}

		r = r.WithContext(service.contextSetUser(r.Context(), *user))
		next(w, r)
	})
}

func (service *LocalService) getCurrentUser(r *http.Request) *domain.User {
	accessToken, err := r.Cookie("accessToken")
	if err != nil {
		return nil
	}

	user, err := service.resolveUser(r.Context(), accessToken.Value)
	if err != nil {
		return nil
	}

	return user
}

// ResolveToken resolves a bearer token to the enriched user for the MCP
// resource server: a local session JWT first, then a fosite opaque token.
func (service *LocalService) ResolveToken(
	ctx context.Context,
	accessToken string,
) (*domain.User, error) {
	user, err := service.resolveUser(ctx, accessToken)
	if err == nil {
		return user, nil
	}
	if service.OAuth2TokenResolver == nil {
		return nil, err
	}

	userID, resolveErr := service.OAuth2TokenResolver.ResolveAccessToken(
		ctx,
		accessToken,
	)
	if resolveErr != nil {
		return nil, err
	}
	if err = service.confirm(ctx, userID); err != nil {
		return nil, err
	}

	row, err := service.usersStore.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	_, hasMFA := service.HasVerifiedTOTP(ctx, accessToken)
	oauthUser := domain.User{
		ID:          row.ID,
		Email:       row.Email,
		Role:        domain.RoleUser,
		AppAccess:   []string{},
		WriteAccess: []string{},
		PrincipalID: "",
		HasMFA:      hasMFA,
		DisplayName: "",
	}
	enriched, err := service.enrichUser(ctx, oauthUser)
	if err != nil {
		return nil, err
	}
	return &enriched, nil
}

// resolveUser returns the enriched user for a token, once Pocket ID confirms they
// may go on. Confirming can change their access, so it comes before the answer.
func (service *LocalService) resolveUser(
	ctx context.Context,
	accessToken string,
) (*domain.User, error) {
	user, err := service.loadUser(ctx, accessToken)
	if err != nil || service.People == nil {
		return user, err
	}
	if err = service.confirm(ctx, user.ID); err != nil {
		return nil, err
	}
	return service.loadUser(ctx, accessToken)
}

func (service *LocalService) confirm(ctx context.Context, userID string) error {
	if service.People == nil {
		return nil
	}
	return service.People.Confirm(ctx, userID)
}

// loadUser returns the enriched user for a token, via the TTL cache, with
// concurrent misses for the same token coalesced by resolveGroup.
func (service *LocalService) loadUser(
	ctx context.Context,
	accessToken string,
) (*domain.User, error) {
	if cached, ok := service.userCache.get(accessToken); ok {
		return &cached, nil
	}

	result, err, _ := service.resolveGroup.Do(accessToken, func() (any, error) {
		user, err := service.GetUser(ctx, accessToken)
		if err != nil {
			return nil, err
		}

		enriched, err := service.enrichUser(ctx, *user)
		if err != nil {
			return nil, err
		}
		service.userCache.set(accessToken, enriched)
		return &enriched, nil
	})
	if err != nil {
		return nil, err
	}
	user, ok := result.(*domain.User)
	if !ok {
		return nil, errors.New("resolveGroup returned unexpected type")
	}
	return user, nil
}

// enrichUser upserts global.app_users and overlays role and app access. DB
// errors are returned, not swallowed: the unenriched user looks like "no
// access" and would be cached for the full TTL.
func (service *LocalService) enrichUser(
	ctx context.Context,
	user domain.User,
) (domain.User, error) {
	if service.appUsersRepo == nil {
		return user, nil
	}

	if err := service.appUsersRepo.Upsert(ctx, user.ID, user.Email); err != nil {
		slog.Default().ErrorContext(ctx, "failed to upsert app user", "error", err)
		return user, err
	}

	enriched, err := service.appUsersRepo.GetByID(ctx, user.ID)
	if err != nil {
		slog.Default().ErrorContext(ctx, "failed to enrich user from db", "error", err)
		return user, err
	}

	return *enriched, nil
}

func (service *LocalService) refreshTokens(
	w http.ResponseWriter,
	r *http.Request,
) *domain.User {
	tokenCookie, err := r.Cookie("refreshToken")

	if err != nil {
		return nil
	}

	user, accessCookie, refreshCookie, err := service.RefreshSession(
		r.Context(),
		tokenCookie.Value,
	)
	if err != nil {
		return nil
	}

	http.SetCookie(w, accessCookie)
	http.SetCookie(w, refreshCookie)

	if user == nil {
		return nil
	}

	if err = service.confirm(r.Context(), user.ID); err != nil {
		return nil
	}
	enriched, err := service.enrichUser(r.Context(), *user)
	if err != nil {
		return nil
	}
	service.userCache.set(accessCookie.Value, enriched)
	return &enriched
}

func (service *LocalService) contextSetUser(
	ctx context.Context,
	user domain.User,
) context.Context {
	if hub := sentry.GetHubFromContext(ctx); hub != nil {
		//nolint:exhaustruct //other fields are optional
		hub.Scope().SetUser(sentry.User{
			ID:    user.ID,
			Email: user.Email,
		})
	}

	ctx = context.WithValue(ctx, constants.AuthChannelContextKey, constants.ChannelBrowser)
	return context.WithValue(ctx, constants.UserContextKey, user)
}

func (service *LocalService) CanOpen(
	ctx context.Context,
	userID, appName string,
) (bool, error) {
	if err := service.confirm(ctx, userID); err != nil {
		return false, err
	}
	user, err := service.appUsersRepo.GetByID(ctx, userID)
	if errors.Is(err, database.ErrResourceNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return user.CanOpen(appName), nil
}

// ManageAccess admits only a person who may manage the app.
func (service *LocalService) ManageAccess(
	appName string,
	next http.HandlerFunc,
) http.HandlerFunc {
	return service.TemplateAccess(func(w http.ResponseWriter, r *http.Request) {
		user, ok := r.Context().Value(constants.UserContextKey).(domain.User)
		if !ok || !user.CanManage(appName) {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		next(w, r)
	})
}

// AppAccess guards only ConnectRPC handlers, so it denies with a plain 403;
// a redirect would be followed silently by fetch().
func (service *LocalService) AppAccess(
	appName string,
	next http.HandlerFunc,
) http.HandlerFunc {
	return service.TemplateAccess(func(w http.ResponseWriter, r *http.Request) {
		user, ok := r.Context().Value(constants.UserContextKey).(domain.User)
		if !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		// Agents reach apps through MCP only, where the grant level binds them.
		if user.Role == domain.RoleAgent {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if user.CanOpen(appName) {
			next(w, r)
			return
		}
		http.Error(w, "forbidden", http.StatusForbidden)
	})
}
