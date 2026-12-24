package food_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/food/api/internal/mealplans/mealplanstest"
	"tools.xdoubleu.com/platform/api/testhelper"
)

const userID = mealplanstest.UserID

func getRoutes() http.Handler {
	return testhelper.BuildMux(testApp)
}

func TestGetDisplayName(t *testing.T) {
	assert.Equal(t, "Food", testApp.GetDisplayName())
}
