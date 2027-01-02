package mcp_test

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	food "tools.xdoubleu.com/apps/food/api"
	"tools.xdoubleu.com/apps/food/api/internal/foodtest"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/family"
	"tools.xdoubleu.com/common/api/gate/gatetest"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

//nolint:gochecknoglobals //needed for tests
var testApp *food.Food

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

//nolint:gochecknoglobals //needed for tests
var familyRepo *family.Repository

// oldServer has the tools on a server where people have other IDs than in Food.
func oldServer() food.Tools {
	return testApp.ToolsFor(func(_ context.Context, id string) (string, error) {
		return strings.TrimPrefix(id, "old-"), nil
	})
}

func onOldServer(user shareddomain.User) shareddomain.User {
	user.ID = "old-" + user.ID
	return user
}

func testRoutes() http.Handler {
	return gatetest.BuildMux(food.Standalone{Food: testApp, Now: time.Now})
}

func TestMain(m *testing.M) {
	testApp, testDB = foodtest.New()
	familyRepo = family.NewFamilyRepository(testDB)
	os.Exit(m.Run())
}
