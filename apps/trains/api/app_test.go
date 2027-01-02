package trains_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	trains "tools.xdoubleu.com/apps/trains/api"
	"tools.xdoubleu.com/apps/trains/api/internal/trainstest"
	"tools.xdoubleu.com/common/api/gate/gatetest"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
	"tools.xdoubleu.com/common/api/testhelper"
)

//nolint:gochecknoglobals //shared across tests
//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

func TestMain(m *testing.M) {
	testDB = trainstest.Migrate()
	os.Exit(m.Run())
}

func TestGetName(t *testing.T) {
	a := trainstest.NewApp(t, testDB)
	assert.Equal(t, "trains", a.GetName())
	assert.Equal(t, "Trains", a.GetDisplayName())
	assert.Empty(t, a.GetDomain())
}

func TestNewAndStart(t *testing.T) {
	a := trains.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(trainstest.UserID),
		logging.NewNopLogger(), testhelper.NewTestConfig(), testDB,
	)
	gatetest.BuildMux(a)
	require.NoError(t, a.Start())
}
