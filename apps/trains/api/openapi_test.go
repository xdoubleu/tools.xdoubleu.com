package trains_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	trains "tools.xdoubleu.com/apps/trains/api"
	"tools.xdoubleu.com/apps/trains/api/internal/trainstest"
)

const description = "openapi.yaml"

// TestDescription keeps the committed description, which the web's types come
// from, equal to the routes. UPDATE_OPENAPI=1 rewrites it.
func TestDescription(t *testing.T) {
	app := trains.Standalone{Trains: trainstest.NewApp(t, testDB)}
	got, err := app.Describe()
	require.NoError(t, err)
	if os.Getenv("UPDATE_OPENAPI") != "" {
		require.NoError(t, os.WriteFile(description, got, 0o600))
	}

	want, err := os.ReadFile(description)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got), "run make openapi")
}
