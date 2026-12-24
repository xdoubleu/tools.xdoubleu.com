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
	n, err := shoppinglistTestApp.CountCustomListItems(
		context.Background(),
		shoppinglistUserID,
	)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, n, 0)
}

func TestCountCustomListItems_StoreFailure(t *testing.T) {
	closed := testhelper.ConnectTestDB(testhelper.NewTestConfig().DBDsn)
	closed.Close()
	a := food.NewShoppingList(
		context.Background(),
		sharedmocks.NewMockedAuthService(shoppinglistUserID),
		logging.NewNopLogger(),
		testhelper.NewTestConfig(),
		closed,
		familyRepo,
	)

	_, err := a.CountCustomListItems(context.Background(), shoppinglistUserID)

	assert.Error(t, err)
}
