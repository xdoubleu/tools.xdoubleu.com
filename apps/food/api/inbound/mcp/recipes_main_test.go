package mcp_test

import (
	"net/http"

	"tools.xdoubleu.com/apps/food/api/internal/foodtest"
	"tools.xdoubleu.com/platform/api/testhelper"
)

const recipesUserID = foodtest.UserID

func getRoutes() http.Handler {
	return testhelper.BuildMux(testApp)
}
