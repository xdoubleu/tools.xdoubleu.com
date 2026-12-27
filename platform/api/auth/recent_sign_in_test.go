package auth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/auth"
)

func TestRequireRecentSignIn_NeedsMoreThanAPassword(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	password, _, err := service.SignInWithEmail(
		ctx, seedUser(t, db)+"@example.com", testPassword,
	)
	require.NoError(t, err)

	assert.ErrorIs(t,
		service.RequireRecentSignIn(ctx, *password), auth.ErrRecentSignInRequired)
	require.Error(t, service.RequireRecentSignIn(ctx, "nonsense"))
}
