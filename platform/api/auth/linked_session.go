package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"tools.xdoubleu.com/kit/api/errortools"
	"tools.xdoubleu.com/platform/api/domain"
)

// OpenSession signs userID in without checking a credential: the caller has
// already established who it is. Pocket ID takes only passkeys, so the session
// counts as MFA like a passkey sign-in.
func (service *LocalService) OpenSession(
	ctx context.Context,
	userID string,
) ([]*http.Cookie, error) {
	if err := service.requireActive(ctx, userID); err != nil {
		return nil, err
	}
	accessToken, err := service.mintAccessToken(userID, aal2)
	if err != nil {
		return nil, err
	}
	refreshToken, err := service.issueRefreshToken(ctx, userID, aal2)
	if err != nil {
		return nil, err
	}
	accessCookie, err := service.CreateCookie(
		domain.AccessScope, accessToken, service.accessExpiry, service.useSecureCookies,
	)
	if err != nil {
		return nil, err
	}
	refreshCookie, err := service.CreateCookie(
		domain.RefreshScope, refreshToken, service.refreshExpiry, service.useSecureCookies,
	)
	if err != nil {
		return nil, err
	}
	return []*http.Cookie{accessCookie, refreshCookie}, nil
}

// SessionUserID returns who a session belongs to.
func (service *LocalService) SessionUserID(
	ctx context.Context,
	accessToken string,
) (string, error) {
	c, _, err := service.parseSessionToken(ctx, accessToken)
	if err != nil {
		return "", err
	}
	return c.Subject, service.requireActive(ctx, c.Subject)
}

// RecentSessionUserID is SessionUserID for changing how someone signs in, which
// needs a sign-in within passkeyRecentSignIn.
func (service *LocalService) RecentSessionUserID(
	ctx context.Context,
	accessToken string,
) (string, error) {
	c, _, err := service.parseSessionToken(ctx, accessToken)
	if err != nil {
		return "", err
	}
	if c.AuthTime == nil || time.Since(c.AuthTime.Time) > passkeyRecentSignIn {
		return "", ErrRecentSignInRequired
	}
	return c.Subject, service.requireActive(ctx, c.Subject)
}

func (service *LocalService) requireActive(ctx context.Context, userID string) error {
	user, err := service.usersStore.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.Deactivated {
		return errortools.NewUnauthorizedError(errors.New("account is deactivated"))
	}
	return nil
}
