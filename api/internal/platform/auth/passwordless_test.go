package auth_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func clearPassword(t *testing.T, db *pgxpool.Pool, userID string) {
	t.Helper()
	_, err := db.Exec(
		context.Background(),
		`UPDATE auth.users SET password_hash = NULL WHERE id = $1`, userID,
	)
	require.NoError(t, err)
}

func TestSignInWithEmail_PasswordlessRefused(t *testing.T) {
	service, db := newTestService(t)
	userID := seedUser(t, db)
	clearPassword(t, db, userID)

	for _, password := range []string{testPassword, "", "!"} {
		_, _, err := service.SignInWithEmail(
			context.Background(), userID+"@example.com", password,
		)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid credentials")
	}
}

func TestPasswordless_NeverAsksForTOTP(t *testing.T) {
	service, db := newTestService(t)
	userID := seedUser(t, db)
	ctx := context.Background()

	email := userID + "@example.com"
	access, refresh, err := service.SignInWithEmail(ctx, email, testPassword)
	require.NoError(t, err)

	// Enrolled while it had a password: the aal1 session is refused...
	enrollment, err := service.EnrollTOTP(ctx, *access)
	require.NoError(t, err)
	verified, _, err := service.VerifyMFA(
		ctx, *access, enrollment.ID, enrollment.ID, totpCode(t, enrollment.Secret),
	)
	require.NoError(t, err)
	_, err = service.GetUser(ctx, *access)
	require.Error(t, err)

	// ...until the account is passwordless: the passkey is the strong factor.
	clearPassword(t, db, userID)
	_, err = service.GetUser(ctx, *access)
	require.NoError(t, err)
	_, _, err = service.SignInWithRefreshToken(ctx, *refresh)
	require.NoError(t, err)

	_, err = service.EnrollTOTP(ctx, *verified)
	require.Error(t, err)
}

func TestPasswordless_UpdatePasswordSetsFirstPassword(t *testing.T) {
	service, db := newTestService(t)
	userID := seedUser(t, db)
	ctx := context.Background()

	email := userID + "@example.com"
	access, _, err := service.SignInWithEmail(ctx, email, testPassword)
	require.NoError(t, err)
	clearPassword(t, db, userID)

	require.NoError(t, service.UpdatePassword(ctx, *access, "", "a-first-password"))
	_, _, err = service.SignInWithEmail(ctx, email, "a-first-password")
	require.NoError(t, err)
}
