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
	signedInAt time.Time,
) ([]*http.Cookie, error) {
	if err := service.requireActive(ctx, userID); err != nil {
		return nil, err
	}
	accessToken, err := service.mintAccessTokenAt(userID, aal2, signedInAt)
	if err != nil {
		return nil, err
	}
	refreshToken, err := service.issueRefreshTokenAt(ctx, userID, aal2, signedInAt)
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

// RequireRecentSignIn refuses a session that wasn't opened with a second factor or
// a passkey within passkeyRecentSignIn: the check before a risky action.
func (service *LocalService) RequireRecentSignIn(
	ctx context.Context,
	accessToken string,
) error {
	if _, err := service.RecentSessionUserID(ctx, accessToken); err != nil {
		return err
	}
	c, err := service.parseAccessToken(accessToken)
	if err != nil {
		return err
	}
	if c.AAL != aal2 {
		return ErrRecentSignInRequired
	}
	return nil
}

// ActiveUser returns userID's user, unless their account is deactivated.
func (service *LocalService) ActiveUser(
	ctx context.Context,
	userID string,
) (*domain.User, error) {
	if err := service.requireActive(ctx, userID); err != nil {
		return nil, err
	}
	return service.appUsersRepo.GetByID(ctx, userID)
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
