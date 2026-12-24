package learningpaths_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	"tools.xdoubleu.com/cmd/wiring"
	"tools.xdoubleu.com/kit/api/crypto"
	"tools.xdoubleu.com/kit/api/logging"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
)

func TestListActivePaths(t *testing.T) {
	paths, err := testApp.ListActivePaths(context.Background(), userID, 3)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(paths), 3)
}

func TestListActivePaths_StoreFailure(t *testing.T) {
	closed := testhelper.ConnectTestDB(testCfg.DBDsn)
	closed.Close()
	sealer, err := crypto.New(testCfg.EncryptionKey)
	require.NoError(t, err)
	a := learningpaths.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(),
		testCfg,
		closed,
		sealer,
		wiring.LearningBooks(testBooks),
		wiring.LearningFeeds(testFeeds),
	)

	_, err = a.ListActivePaths(context.Background(), userID, 3)

	assert.Error(t, err)
}
