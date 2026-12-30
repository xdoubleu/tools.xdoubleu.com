package learningpaths_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	"tools.xdoubleu.com/platform/api/jobqueue"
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
		config.Config{},
		//nolint:exhaustruct // only reminders is needed
		learningpaths.Elsewhere{Reminders: reminders},
	)
	require.Equal(t, "learningpaths", app.GetName())
	require.NotNil(t, app.Routes)
	require.NoError(t, jobqueue.CreateTable(context.Background(), testDB))
	require.NoError(t, app.Start())
	require.NoError(t, app.Shutdown(context.Background()))
}

func TestStandaloneCallbackAndUnavailableLinks(t *testing.T) {
	cfg := config.Config{} //nolint:exhaustruct // only routes are needed
	app := learningpaths.NewStandalone(
		context.Background(), sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(), testDB, cfg,
		//nolint:exhaustruct // nil apps are unavailable
		learningpaths.Elsewhere{},
	)
	mux := gatetest.BuildMux(app)
	for _, path := range []string{
		"/learningpaths/books?query=x",
		"/learningpaths/feed-items?query=x",
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, path)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/learningpaths/oauth/todoist/callback?state=x&code=y", nil))
	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Contains(t, rec.Header().Get("Location"), "todoist_error=1")
}
