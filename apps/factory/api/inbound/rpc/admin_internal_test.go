package rpc

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/kit/api/constants"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

func asPerson(access ...string) context.Context {
	//nolint:exhaustruct // only the fields access depends on
	user := shareddomain.User{
		ID: "someone", Role: shareddomain.RoleUser, AppAccess: access,
	}
	return context.WithValue(context.Background(), constants.UserContextKey, user)
}

func TestOnlyFactoryAdminManagesTheFactory(t *testing.T) {
	admin, err := adminFrom(asPerson(appName, shareddomain.AdminGrant(appName)))
	require.NoError(t, err)
	assert.True(t, admin.Admin)

	member, err := actorFrom(asPerson(appName))
	require.NoError(t, err, "factory access opens the board")
	assert.False(t, member.Admin)

	repos := &repoConnectHandler{app: nil}
	runners := &runnerAdminHandler{app: nil}
	monitoring := &monitoringHandler{app: nil}
	calls := map[string]func(context.Context) error{
		"create repo": func(ctx context.Context) error {
			_, e := repos.CreateRepo(ctx, &factoryv1.CreateRepoRequest{})
			return e
		},
		"update repo": func(ctx context.Context) error {
			_, e := repos.UpdateRepo(ctx, &factoryv1.UpdateRepoRequest{})
			return e
		},
		"archive repo": func(ctx context.Context) error {
			_, e := repos.ArchiveRepo(ctx, &factoryv1.ArchiveRepoRequest{})
			return e
		},
		"new alert secret": func(ctx context.Context) error {
			_, e := repos.RegenerateAlertSecret(
				ctx, &factoryv1.RegenerateAlertSecretRequest{})
			return e
		},
		"list runners": func(ctx context.Context) error {
			_, e := runners.ListRunners(ctx, &factoryv1.ListRunnersRequest{})
			return e
		},
		"create runner": func(ctx context.Context) error {
			_, e := runners.CreateRunner(ctx, &factoryv1.CreateRunnerRequest{})
			return e
		},
		"revoke runner": func(ctx context.Context) error {
			_, e := runners.RevokeRunner(ctx, &factoryv1.RevokeRunnerRequest{})
			return e
		},
		"monitoring": func(ctx context.Context) error {
			_, e := monitoring.GetMonitoring(ctx, &factoryv1.GetMonitoringRequest{})
			return e
		},
	}
	for name, call := range calls {
		for who, ctx := range map[string]context.Context{
			"factory access only": asPerson(appName),
			"another app's admin": asPerson(shareddomain.AdminGrant("books")),
		} {
			var denied *connect.Error
			require.ErrorAs(t, call(ctx), &denied, name+", "+who)
			assert.Equal(t, connect.CodePermissionDenied, denied.Code(), name+", "+who)
		}
	}
}
