// Package adapters implements the identity services' ports over the rest of
// the platform: the user directory.
package adapters

import (
	"context"

	"tools.xdoubleu.com/platform/api/account"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/identity/oauth2as"
)

// UserReader reads a user's DB record.
type UserReader interface {
	GetByID(ctx context.Context, id string) (*domain.User, error)
}

func resolved(user *domain.User) oauth2as.ResolvedUser {
	return oauth2as.ResolvedUser{
		ID:          user.ID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		IsAdmin:     user.Role == domain.RoleAdmin,
	}
}

// SessionReader resolves an access token to its user.
type SessionReader interface {
	GetUser(ctx context.Context, accessToken string) (*domain.User, error)
}

// Sessions resolves a browser session with the DB role and display name overlaid.
type Sessions struct {
	Sessions SessionReader
	Users    UserReader
}

// SessionUser resolves accessToken to a user.
func (s Sessions) SessionUser(
	ctx context.Context, accessToken string,
) (oauth2as.ResolvedUser, error) {
	user, err := s.Sessions.GetUser(ctx, accessToken)
	if err != nil {
		return oauth2as.ResolvedUser{}, err
	}
	// The bare auth-schema user always has RoleUser and no display name.
	if dbUser, dbErr := s.Users.GetByID(ctx, user.ID); dbErr == nil {
		return resolved(dbUser), nil
	}
	return resolved(user), nil
}

var _ UserReader = (*account.AppUsersRepository)(nil)
