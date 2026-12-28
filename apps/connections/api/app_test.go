package connections_test

import (
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	connections "tools.xdoubleu.com/apps/connections/api"
	"tools.xdoubleu.com/apps/connections/api/internal/connectionstest"
	"tools.xdoubleu.com/platform/api/service"
)

//nolint:gochecknoglobals //needed for tests
var testApp *connections.Connections

func TestMain(m *testing.M) {
	testApp = connectionstest.New(connectionstest.DB(), connectionstest.Env(), nil)
	os.Exit(m.Run())
}

func TestItRunsOnItsOwnAndOtherAppsCanAsk(t *testing.T) {
	assert.Equal(t, "connections", testApp.GetName())
	assert.Implements(t, (*service.App)(nil), testApp)
	assert.Implements(t, (*service.Asked)(nil), testApp)
}

func TestItDoesNotStartWithoutAKeyToSealWith(t *testing.T) {
	for _, key := range []string{"", "not base64!", "c2hvcnQ="} {
		_, err := connections.ReadSettings(func(string) string { return key })
		require.ErrorContains(t, err, "ENCRYPTION_KEY")
	}
}

func TestItsKeysDoNotFollowARedirect(t *testing.T) {
	env := connectionstest.Env()
	set, err := connections.ReadSettings(func(name string) string { return env[name] })
	require.NoError(t, err)
	require.ErrorIs(t, set.Client.CheckRedirect(nil, nil), http.ErrUseLastResponse)
}
