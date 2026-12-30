package learningpaths_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	"tools.xdoubleu.com/kit/api/logging"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
)

func TestStandaloneWiresTodosReminders(t *testing.T) {
	reminders := learningpaths.NewTodosReminders(
		testDB, "http://127.0.0.1:1", "", logging.NewNopLogger(),
	)
	app := learningpaths.NewStandalone(
		context.Background(), sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(), testDB,
		//nolint:exhaustruct // only reminders is needed
		learningpaths.Elsewhere{Reminders: reminders},
	)
	require.Equal(t, "learningpaths", app.GetName())
	require.NotNil(t, app.Routes)
}
