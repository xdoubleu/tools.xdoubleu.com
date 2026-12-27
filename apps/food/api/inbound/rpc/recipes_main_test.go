package rpc_test

import (
	"net/http"

	"tools.xdoubleu.com/apps/food/api/internal/foodtest"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
)

const recipesUserID = foodtest.UserID

func recipesGetRoutes() http.Handler {
	return gatetest.BuildMux(testApp)
}
