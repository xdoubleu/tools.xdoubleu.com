package recipes_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	recipes "tools.xdoubleu.com/apps/recipes/api"
	"tools.xdoubleu.com/apps/recipes/api/internal/recipestest"
)

//nolint:gochecknoglobals //needed for tests
var testApp *recipes.Recipes

func TestMain(m *testing.M) {
	testApp, _ = recipestest.New()
	os.Exit(m.Run())
}

func TestGetDisplayName(t *testing.T) {
	assert.Equal(t, "Recipes", testApp.GetDisplayName())
}
