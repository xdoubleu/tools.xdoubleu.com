package food_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	food "tools.xdoubleu.com/apps/food/api"
	"tools.xdoubleu.com/apps/food/api/internal/shoppinglist/shoppinglisttest"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/family"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
)

const shoppinglistUserID = shoppinglisttest.UserID

func upstreamApps() []shoppinglisttest.Migrator {
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	auth := sharedmocks.NewMockedAuthService(shoppinglistUserID)
	families := family.NewFamilyRepository(db)
	return []shoppinglisttest.Migrator{
		food.NewRecipes(
			context.Background(), auth, logging.NewNopLogger(), cfg, db, families,
		),
		food.NewMealPlans(
			context.Background(), auth, logging.NewNopLogger(), cfg, db, families,
		),
	}
}

func TestShoppingListGetDisplayName(t *testing.T) {
	assert.Equal(t, "Shopping List", shoppinglistTestApp.GetDisplayName())
}
