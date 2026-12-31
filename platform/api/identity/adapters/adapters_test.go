//nolint:exhaustruct // fakes and fixtures set only the fields a test reads
package adapters_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/identity/adapters"
)

type userReader struct {
	user *domain.User
	err  error
}

func (u userReader) GetByID(context.Context, string) (*domain.User, error) {
	return u.user, u.err
}

func dbUser(role domain.Role) *domain.User {
	return &domain.User{
		ID: "u1", Email: "db@example.com", DisplayName: "DB Name", Role: role,
		AppAccess: nil, WriteAccess: nil, PrincipalID: "", HasMFA: false,
	}
}

type sessionReader struct {
	user *domain.User
	err  error
}

func (s sessionReader) GetUser(context.Context, string) (*domain.User, error) {
	return s.user, s.err
}

func TestSessionsOverlayTheDBRecordOnTheSessionUser(t *testing.T) {
	bare := &domain.User{
		ID: "u1", Email: "jwt@example.com", DisplayName: "", Role: domain.RoleUser,
		AppAccess: nil, WriteAccess: nil, PrincipalID: "", HasMFA: false,
	}
	sessions := adapters.Sessions{
		Sessions: sessionReader{user: bare},
		Users:    userReader{user: dbUser(domain.RoleAdmin)},
	}

	got, err := sessions.SessionUser(context.Background(), "tok")

	require.NoError(t, err)
	assert.Equal(t, "db@example.com", got.Email)
	assert.Equal(t, "DB Name", got.DisplayName)
	assert.True(t, got.IsAdmin)
}

func TestSessionsFallBackToTheSessionUserWithoutADBRecord(t *testing.T) {
	bare := &domain.User{
		ID: "u1", Email: "jwt@example.com", DisplayName: "", Role: domain.RoleUser,
		AppAccess: nil, WriteAccess: nil, PrincipalID: "", HasMFA: false,
	}
	sessions := adapters.Sessions{
		Sessions: sessionReader{user: bare},
		Users:    userReader{err: errors.New("not found")},
	}

	got, err := sessions.SessionUser(context.Background(), "tok")

	require.NoError(t, err)
	assert.Equal(t, "jwt@example.com", got.Email)
	assert.False(t, got.IsAdmin)
}

func TestSessionsRefuseAnInvalidSession(t *testing.T) {
	sessions := adapters.Sessions{
		Sessions: sessionReader{err: errors.New("expired")},
		Users:    userReader{user: dbUser(domain.RoleAdmin)},
	}

	_, err := sessions.SessionUser(context.Background(), "tok")

	assert.Error(t, err)
}
