package rpc_test

import (
	"net/http"

	"tools.xdoubleu.com/apps/food/api/internal/foodtest"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
)

const userID = foodtest.UserID

func getRoutes() http.Handler {
	return gatetest.BuildMux(testApp)
}
