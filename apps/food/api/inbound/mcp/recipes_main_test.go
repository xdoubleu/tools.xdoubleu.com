package mcp_test

import (
	"net/http"

	"tools.xdoubleu.com/apps/food/api/internal/recipes/recipestest"
	"tools.xdoubleu.com/platform/api/testhelper"
)

const recipesUserID = recipestest.UserID

func getRoutes() http.Handler {
	return testhelper.BuildMux(recipesTestApp)
}
