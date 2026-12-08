//nolint:exhaustruct,mnd,gochecknoglobals // fixtures set what a case needs
package jobapitest

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/sqlite"
)

var admin = models.Actor{
	Kind: models.ActorHuman, ID: "u1", Browser: true, Admin: true,
}

// InProcess is a Fixture over an in-memory SQLite board and local.JobAPI, with the
// services behind it.
func InProcess(t *testing.T) (Fixture, *services.Services) {
	t.Helper()
	ctx := t.Context()
	store, err := sqlite.Open(ctx, ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	svc := local.NewServices(store, nil)

	_, code, err := svc.Runners.Create(ctx, admin, "mac",
		func(context.Context) error { return nil })
	require.NoError(t, err)
	token, _, err := svc.Runners.Pair(ctx, code, "v1")
	require.NoError(t, err)

	repo, err := store.Repos.Create(ctx, models.Repo{
		Owner: "o", Name: "n", DefaultBranch: "main", TimeLimitMinutes: 60,
	})
	require.NoError(t, err)

	return Fixture{
		API:   local.NewJobAPI(svc, 20*time.Millisecond),
		Token: token,
		Queue: func(t *testing.T) string {
			t.Helper()
			task, createErr := store.Tasks.Create(ctx, models.Task{
				RepoID: repo.ID, Title: "do it", Priority: models.PriorityP2,
			}, admin)
			require.NoError(t, createErr)
			_, runErr := svc.Jobs.Run(ctx, admin, task.ID)
			require.NoError(t, runErr)
			return models.TaskRef(task.Number)
		},
		Stop: func(t *testing.T, ref string) {
			t.Helper()
			id, resolveErr := svc.Tasks.Resolve(ctx, ref)
			require.NoError(t, resolveErr)
			_, stopErr := svc.Jobs.Stop(ctx, admin, id)
			require.NoError(t, stopErr)
		},
	}, svc
}
