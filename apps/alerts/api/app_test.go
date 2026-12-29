package alerts_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	alerts "tools.xdoubleu.com/apps/alerts/api"
	"tools.xdoubleu.com/apps/alerts/api/internal/alertstest"
	"tools.xdoubleu.com/platform/api/service"
)

func TestItRunsOnItsOwn(t *testing.T) {
	app := alertstest.New(testDB, alertstest.Env(), nil)
	assert.Equal(t, "alerts", app.GetName())
	assert.Equal(t, "Alerts", app.GetDisplayName())
	assert.Implements(t, (*service.App)(nil), app)
	assert.NoError(t, app.Start())
	assert.NoError(t, app.Shutdown(t.Context()))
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
