package alerts_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	alerts "tools.xdoubleu.com/apps/alerts/api"
	"tools.xdoubleu.com/apps/alerts/api/internal/alertstest"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/factoryboard"
	"tools.xdoubleu.com/platform/api/push"
	"tools.xdoubleu.com/platform/api/service"
)

func TestItRunsOnItsOwn(t *testing.T) {
	app := alertstest.New(testDB, alertstest.Env(), nil)
	assert.Equal(t, "alerts", app.GetName())
	assert.Equal(t, "Alerts", app.GetDisplayName())
	assert.Implements(t, (*service.App)(nil), app)
	assert.NoError(t, app.Start())
	// Starting again collides on the issue-signal job's ID, proving it registered.
	assert.ErrorContains(t, app.Start(), "already exists")
	assert.NoError(t, app.Shutdown(t.Context()))
}

func TestNewUsesTheProcessPushService(t *testing.T) {
	set, err := alerts.ReadSettings(func(name string) string {
		return alertstest.Env()[name]
	})
	require.NoError(t, err)
	ctx := push.WithService(context.Background(),
		push.NewService(nil, nil, "", logging.NewNopLogger()))
	a := alerts.New(ctx, logging.NewNopLogger(), set, testDB)
	assert.Equal(t, "alerts", a.GetName())
}

func TestItDoesNotStartWithoutAKeyToSealWith(t *testing.T) {
	for _, key := range []string{"", "not base64!", "c2hvcnQ="} {
		_, err := alerts.ReadSettings(func(string) string { return key })
		require.ErrorContains(t, err, "ENCRYPTION_KEY")
	}
}

func TestItsKeysDoNotFollowARedirect(t *testing.T) {
	env := alertstest.Env()
	set, err := alerts.ReadSettings(func(name string) string { return env[name] })
	require.NoError(t, err)
	require.ErrorIs(t, set.Client.CheckRedirect(nil, nil), http.ErrUseLastResponse)
	assert.Equal(t, 10*time.Second, set.Client.Timeout)
}

const truncateAlertsTables = `TRUNCATE alerts.rules, alerts.todos_hooks,
	alerts.deliveries, alerts.settings`

func TestStartEnsuresFactoryBoardHook(t *testing.T) {
	ctx := context.Background()
	_, err := testDB.Exec(ctx, truncateAlertsTables)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, cleanErr := testDB.Exec(ctx, truncateAlertsTables)
		require.NoError(t, cleanErr)
	})

	hookURL := "https://todos.xdoubleu.com/board-hooks/key/" + factoryboard.HookID
	env := alertstest.Env()
	env["TODOS_BOARD_HOOK_URL"] = hookURL
	app := alertstest.New(testDB, env, nil)
	require.NoError(t, app.Start())

	var id, name, storedURL string
	require.NoError(t, testDB.QueryRow(ctx, `
		SELECT id::text, name, url FROM alerts.todos_hooks`).
		Scan(&id, &name, &storedURL))
	assert.Equal(t, factoryboard.HookID, id)
	assert.Equal(t, "Factory board", name)
	assert.Equal(t, hookURL, storedURL)

	// A deploy with a new key updates the same row, still only one.
	nextURL := "https://todos.xdoubleu.com/board-hooks/rotated/" +
		factoryboard.HookID
	env["TODOS_BOARD_HOOK_URL"] = nextURL
	app = alertstest.New(testDB, env, nil)
	require.NoError(t, app.Start())
	require.NoError(t, testDB.QueryRow(ctx, `
		SELECT id::text, url FROM alerts.todos_hooks`).Scan(&id, &storedURL))
	assert.Equal(t, factoryboard.HookID, id)
	assert.Equal(t, nextURL, storedURL)
	var count int
	require.NoError(t, testDB.QueryRow(ctx,
		"SELECT count(*) FROM alerts.todos_hooks").Scan(&count))
	assert.Equal(t, 1, count)

	// Without the URL nothing is added.
	_, err = testDB.Exec(ctx, truncateAlertsTables)
	require.NoError(t, err)
	app = alertstest.New(testDB, alertstest.Env(), nil)
	require.NoError(t, app.Start())
	require.NoError(t, testDB.QueryRow(ctx,
		"SELECT count(*) FROM alerts.todos_hooks").Scan(&count))
	assert.Zero(t, count)

	// A malformed address is refused before startup.
	bad := alertstest.Env()
	bad["TODOS_BOARD_HOOK_URL"] = "ftp://todos.example/hook"
	_, err = alerts.ReadSettings(func(name string) string { return bad[name] })
	require.ErrorContains(t, err, "TODOS_BOARD_HOOK_URL")
}
