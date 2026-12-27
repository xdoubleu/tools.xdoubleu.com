package food_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/food/api/internal/foodtest"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
)

const userID = foodtest.UserID

func getRoutes() http.Handler {
	return gatetest.BuildMux(testApp)
}

func TestGetDisplayName(t *testing.T) {
	assert.Equal(t, "Food", testApp.GetDisplayName())
}
