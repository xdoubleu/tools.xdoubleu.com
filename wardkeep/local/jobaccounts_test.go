package local_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/services"
)

func TestJobAccountsLifecycle(t *testing.T) {
	ctx := t.Context()
	accounts := local.NewJobAccounts()
	scope := services.JobScope{JobID: uuid.New(), TaskID: uuid.New()}
	client, secret, err := accounts.CreateForJob(ctx, "", "", scope)
	require.NoError(t, err)

	user, ok, err := accounts.UserForJob(ctx, scope.JobID)
	require.NoError(t, err)
	require.True(t, ok)
	got, err := accounts.ScopeOf(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, scope, *got)
	active, _ := accounts.ActiveJobs(ctx)
	assert.Equal(t, []uuid.UUID{scope.JobID}, active)

	tok, life, ok := accounts.Mint(client, secret)
	require.True(t, ok)
	assert.Equal(t, local.TokenLife, life)
	assert.Equal(t, user, mustUser(t, accounts, tok))

	require.NoError(t, accounts.RevokeForJob(ctx, scope.JobID))
	_, ok = accounts.UserOf(tok)
	assert.False(t, ok, "a revoked account's token stops")
	_, _, ok = accounts.Mint(client, secret)
	assert.False(t, ok, "a revoked account's secret stops")
	active, _ = accounts.ActiveJobs(ctx)
	assert.Empty(t, active)
	_, ok, _ = accounts.UserForJob(ctx, scope.JobID)
	assert.True(t, ok, "the account is still known after it ends")
}

func TestJobAccountsUnknowns(t *testing.T) {
	ctx := t.Context()
	accounts := local.NewJobAccounts()
	got, err := accounts.ScopeOf(ctx, uuid.New())
	require.NoError(t, err)
	assert.Nil(t, got)
	_, ok, _ := accounts.UserForJob(ctx, uuid.New())
	assert.False(t, ok)
	require.NoError(t, accounts.RevokeForJob(ctx, uuid.New()))
	_, _, ok = accounts.Mint("job-none", "x")
	assert.False(t, ok)
	_, ok = accounts.UserOf("nope")
	assert.False(t, ok)
	names, err := accounts.OwnerNames(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, names)
}

func TestJobAccountsTokenExpires(t *testing.T) {
	accounts := local.NewJobAccounts()
	now := time.Now()
	accounts.SetClock(func() time.Time { return now })
	scope := services.JobScope{JobID: uuid.New(), TaskID: uuid.New()}
	client, secret, err := accounts.CreateForJob(t.Context(), "", "", scope)
	require.NoError(t, err)
	tok, _, ok := accounts.Mint(client, secret)
	require.True(t, ok)

	now = now.Add(local.TokenLife - time.Second)
	_, ok = accounts.UserOf(tok)
	assert.True(t, ok)
	now = now.Add(time.Second)
	_, ok = accounts.UserOf(tok)
	assert.False(t, ok)
}

func mustUser(t *testing.T, a *local.JobAccounts, tok string) uuid.UUID {
	t.Helper()
	user, ok := a.UserOf(tok)
	require.True(t, ok)
	return user
}
