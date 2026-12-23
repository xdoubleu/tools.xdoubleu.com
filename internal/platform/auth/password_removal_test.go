package auth_test

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/kit/crypto"
	"tools.xdoubleu.com/internal/kit/testhelper"
	"tools.xdoubleu.com/internal/platform/auth"
)

// passkeyUser signs in with the password and registers one passkey.
func passkeyUser(
	t *testing.T,
) (*auth.LocalService, *recordingMailer, string, string, *auth.Passkey) {
	t.Helper()
	service, _, mail, userID := newRecoveryService(t)
	access, _, err := service.SignInWithEmail(
		t.Context(), userID+"@example.com", testPassword,
	)
	require.NoError(t, err)
	return service, mail, userID, *access, addPasskey(t, service, *access, "Laptop")
}

func TestRemovePassword_NeedsAPasskey(t *testing.T) {
	service, _, mail, userID := newRecoveryService(t)
	access, _, err := service.SignInWithEmail(
		t.Context(), userID+"@example.com", testPassword,
	)
	require.NoError(t, err)

	err = service.RemovePassword(t.Context(), *access)
	require.ErrorIs(t, err, auth.ErrPasskeyRequired)
	has, err := service.HasPassword(t.Context(), *access)
	require.NoError(t, err)
	assert.True(t, has)
	assert.Zero(t, mail.count())
}

func TestRemovePassword_StaleSignInRefused(t *testing.T) {
	service, mail, userID, _, _ := passkeyUser(t)
	stale := staleToken(t, userID, passkeyRecent+time.Minute)

	err := service.RemovePassword(t.Context(), stale)
	require.ErrorIs(t, err, auth.ErrRecentSignInRequired)
	has, err := service.HasPassword(t.Context(), stale)
	require.NoError(t, err)
	assert.True(t, has)
	assert.Zero(t, mail.count())
}

func TestRemovePassword_ClearsPasswordAndTOTPAndNotifies(t *testing.T) {
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	t.Cleanup(db.Close)
	sealer, err := crypto.New(cfg.EncryptionKey)
	require.NoError(t, err)
	mail := &recordingMailer{mu: sync.Mutex{}, sent: nil}
	service := auth.NewService(cfg, auth.NewRepository(db), nil, sealer, mail)
	userID := seedUser(t, db)
	ctx := t.Context()
	access, _, err := service.SignInWithEmail(ctx, userID+"@example.com", testPassword)
	require.NoError(t, err)
	addPasskey(t, service, *access, "Laptop")

	enrollment, err := service.EnrollTOTP(ctx, *access)
	require.NoError(t, err)
	verified, _, err := service.VerifyMFA(
		ctx, *access, enrollment.ID, enrollment.ID, totpCode(t, enrollment.Secret),
	)
	require.NoError(t, err)

	require.NoError(t, service.RemovePassword(ctx, *verified))

	has, err := service.HasPassword(ctx, *verified)
	require.NoError(t, err)
	assert.False(t, has)
	_, hasTOTP := service.HasVerifiedTOTP(ctx, *verified)
	assert.False(t, hasTOTP)
	_, _, err = service.SignInWithEmail(ctx, userID+"@example.com", testPassword)
	require.Error(t, err)

	assert.Equal(t, 1, mail.count())
	assert.Equal(t, userID+"@example.com", mail.last().to)
	assert.Contains(t, mail.last().subject, "removed")

	require.ErrorIs(t, service.RemovePassword(ctx, *verified), auth.ErrNoPassword)
}

func TestRemovePasskey_LastOneRefusedWithoutPassword(t *testing.T) {
	service, _, _, access, first := passkeyUser(t)
	ctx := t.Context()
	second := addPasskey(t, service, access, "Phone")
	require.NoError(t, service.RemovePassword(ctx, access))

	require.NoError(t, service.RemovePasskey(ctx, access, second.ID))
	require.ErrorIs(t, service.RemovePasskey(ctx, access, first.ID), auth.ErrLastPasskey)
	list, err := service.ListPasskeys(ctx, access)
	require.NoError(t, err)
	assert.Len(t, list, 1)
}

func TestSetPassword_AfterRemovalWorksAndNotifies(t *testing.T) {
	service, mail, userID, access, passkey := passkeyUser(t)
	ctx := t.Context()
	require.NoError(t, service.RemovePassword(ctx, access))
	require.ErrorIs(t, service.RemovePasskey(ctx, access, passkey.ID), auth.ErrLastPasskey)

	require.NoError(t, service.UpdatePassword(ctx, access, "", "a-brand-new-password"))
	_, _, err := service.SignInWithEmail(
		ctx, userID+"@example.com", "a-brand-new-password",
	)
	require.NoError(t, err)

	assert.Equal(t, 2, mail.count())
	assert.Equal(t, userID+"@example.com", mail.last().to)
	assert.Contains(t, mail.last().subject, "set")

	// With a password again, the last passkey may go.
	fresh, _, err := service.SignInWithEmail(
		ctx, userID+"@example.com", "a-brand-new-password",
	)
	require.NoError(t, err)
	require.NoError(t, service.RemovePasskey(ctx, *fresh, passkey.ID))
}

func TestSetPassword_StaleSignInRefused(t *testing.T) {
	service, mail, userID, access, _ := passkeyUser(t)
	require.NoError(t, service.RemovePassword(t.Context(), access))
	stale := staleToken(t, userID, passkeyRecent+time.Minute)

	err := service.UpdatePassword(t.Context(), stale, "", "a-brand-new-password")
	require.ErrorIs(t, err, auth.ErrRecentSignInRequired)
	assert.Equal(t, 1, mail.count())
}

func TestPasswordRemoval_RequireSession(t *testing.T) {
	service, _, _, _ := newRecoveryService(t)

	_, err := service.HasPassword(t.Context(), "garbage")
	require.Error(t, err)
	require.Error(t, service.RemovePassword(t.Context(), "garbage"))
}

func TestPasswordRemoval_WorksWithoutAMailer(t *testing.T) {
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	t.Cleanup(db.Close)
	service := auth.NewService(cfg, auth.NewRepository(db), nil, nil, nil)
	userID := seedUser(t, db)
	access, _, err := service.SignInWithEmail(
		t.Context(), userID+"@example.com", testPassword,
	)
	require.NoError(t, err)
	addPasskey(t, service, *access, "Laptop")

	require.NoError(t, service.RemovePassword(t.Context(), *access))
	require.NoError(t, service.UpdatePassword(
		t.Context(), *access, "", "a-brand-new-password",
	))
}
