package auth_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/kit/testhelper"
	"tools.xdoubleu.com/internal/platform/auth"
)

// CreateUser isn't reachable through LocalService (no sign-up flow).
func TestRepository_CreateUser(t *testing.T) {
	db := testhelper.ConnectTestDB(testhelper.NewTestConfig().DBDsn)
	t.Cleanup(db.Close)
	repo := auth.NewRepository(db)

	email := uuid.NewString() + "@example.com"
	hash := "some-bcrypt-hash"
	user, err := repo.CreateUser(context.Background(), email, &hash)
	require.NoError(t, err)
	assert.Equal(t, email, user.Email)
	require.NotNil(t, user.PasswordHash)
	assert.Equal(t, hash, *user.PasswordHash)
	assert.NotEmpty(t, user.ID)

	got, err := repo.GetUserByEmail(context.Background(), email)
	require.NoError(t, err)
	assert.Equal(t, user.ID, got.ID)
}

func TestRepository_CreateUser_Passwordless(t *testing.T) {
	db := testhelper.ConnectTestDB(testhelper.NewTestConfig().DBDsn)
	t.Cleanup(db.Close)
	repo := auth.NewRepository(db)

	email := uuid.NewString() + "@example.com"
	user, err := repo.CreateUser(context.Background(), email, nil)
	require.NoError(t, err)
	assert.Nil(t, user.PasswordHash)

	got, err := repo.GetUserByEmail(context.Background(), email)
	require.NoError(t, err)
	assert.Nil(t, got.PasswordHash)
}

func TestRepository_GetTOTPFactor_NotFound(t *testing.T) {
	db := testhelper.ConnectTestDB(testhelper.NewTestConfig().DBDsn)
	t.Cleanup(db.Close)
	repo := auth.NewRepository(db)

	_, err := repo.GetTOTPFactor(context.Background(), uuid.New())
	require.Error(t, err)
}

func TestRepository_GetUnusedRecoveryCodes_Empty(t *testing.T) {
	db := testhelper.ConnectTestDB(testhelper.NewTestConfig().DBDsn)
	t.Cleanup(db.Close)
	repo := auth.NewRepository(db)

	codes, err := repo.GetUnusedRecoveryCodes(context.Background(), uuid.NewString())
	require.NoError(t, err)
	assert.Empty(t, codes)
}

func TestRepository_SetDeactivated(t *testing.T) {
	db := testhelper.ConnectTestDB(testhelper.NewTestConfig().DBDsn)
	t.Cleanup(db.Close)
	repo := auth.NewRepository(db)
	ctx := context.Background()

	hash := "hash"
	user, err := repo.CreateUser(ctx, uuid.NewString()+"@example.com", &hash)
	require.NoError(t, err)
	assert.False(t, user.Deactivated)

	require.NoError(t, repo.SetDeactivated(ctx, user.ID))
	require.NoError(t, repo.SetDeactivated(ctx, user.ID), "repeatable")
	got, err := repo.GetUserByEmail(ctx, user.Email)
	require.NoError(t, err)
	assert.True(t, got.Deactivated)
}
