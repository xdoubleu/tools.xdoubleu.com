package factory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/platform/factory/internal/repositories"
	"tools.xdoubleu.com/wardkeep/storetest"
)

func TestPostgresStoresKeepTheContract(t *testing.T) {
	storetest.Run(t, func(t *testing.T) storetest.Stores {
		ctx := context.Background()
		_, err := testDB.Exec(ctx, `
			DELETE FROM factory.chat_sessions;
			DELETE FROM factory.jobs;
			DELETE FROM factory.tasks;
			DELETE FROM factory.runners;
			DELETE FROM factory.routines;
			DELETE FROM factory.lingering_pull_requests;
			DELETE FROM factory.ci_agreements`)
		require.NoError(t, err)
		_, err = testDB.Exec(ctx, `UPDATE factory.board_settings SET
			pickup_paused = false, image_digest = NULL, path_rules_backfilled = false`)
		require.NoError(t, err)

		repos := repositories.New(testDB)
		return storetest.Stores{
			Tasks: repos.Tasks, Repos: repos.Repos, Settings: repos.Settings,
			Runners: repos.Runners, Jobs: repos.Jobs, Events: repos.Events,
			Linked: repos.Linked, Lingering: repos.Lingering,
			Routines: repos.Routines, Chats: repos.Chats, CI: repos.CI,
		}
	})
}
