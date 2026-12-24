package rpc_test

import (
	"net/http"

	"tools.xdoubleu.com/apps/food/api/internal/shoppinglist/shoppinglisttest"
	"tools.xdoubleu.com/platform/api/testhelper"
)

const shoppinglistUserID = shoppinglisttest.UserID

func shoppinglistGetRoutes() http.Handler {
	return testhelper.BuildMux(testApp)
}
