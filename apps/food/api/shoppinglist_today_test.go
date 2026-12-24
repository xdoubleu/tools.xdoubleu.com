package food_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	food "tools.xdoubleu.com/apps/food/api"
	"tools.xdoubleu.com/kit/api/logging"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
)

func TestCountCustomListItems(t *testing.T) {
	n, err := testApp.ShoppingList.CountCustomListItems(
		context.Background(),
		userID,
	)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, n, 0)
}

func TestCountCustomListItems_StoreFailure(t *testing.T) {
	closed := testhelper.ConnectTestDB(testhelper.NewTestConfig().DBDsn)
	closed.Close()
	a := food.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(),
		testhelper.NewTestConfig(),
		closed,
		familyRepo,
	).ShoppingList

	_, err := a.CountCustomListItems(context.Background(), userID)

	assert.Error(t, err)
}
