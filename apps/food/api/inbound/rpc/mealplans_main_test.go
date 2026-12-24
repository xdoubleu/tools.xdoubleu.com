package rpc_test

import (
	"net/http"

	"tools.xdoubleu.com/apps/food/api/internal/mealplans/mealplanstest"
	"tools.xdoubleu.com/platform/api/testhelper"
)

const userID = mealplanstest.UserID

func getRoutes() http.Handler {
	return testhelper.BuildMux(testApp)
}
