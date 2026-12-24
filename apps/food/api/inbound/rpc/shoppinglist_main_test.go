package rpc_test

import (
	"net/http"

	"tools.xdoubleu.com/apps/food/api/internal/foodtest"
	"tools.xdoubleu.com/platform/api/testhelper"
)

const shoppinglistUserID = foodtest.UserID

func shoppinglistGetRoutes() http.Handler {
	return testhelper.BuildMux(testApp)
}
