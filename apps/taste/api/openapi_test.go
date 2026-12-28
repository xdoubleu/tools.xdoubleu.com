package taste_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	taste "tools.xdoubleu.com/apps/taste/api"
	"tools.xdoubleu.com/apps/taste/api/internal/tastetest"
)

const description = "openapi.yaml"

// TestDescription keeps the committed description, which the web's types come
// from, equal to the routes. UPDATE_OPENAPI=1 rewrites it.
func TestDescription(t *testing.T) {
	app := tastetest.NewShowsApp(tastetest.UserID, tastetest.FakeITunes{})
	got, err := taste.Standalone{Taste: app}.Describe()
	require.NoError(t, err)
	if os.Getenv("UPDATE_OPENAPI") != "" {
		require.NoError(t, os.WriteFile(description, got, 0o600))
	}

	want, err := os.ReadFile(description)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got), "run make openapi")
}

// TestStandaloneRunsNoJobs has no one to run them for: it starts without an
// auth service.
func TestStandaloneRunsNoJobs(t *testing.T) {
	app := tastetest.NewShowsApp(tastetest.UserID, tastetest.FakeITunes{})
	assert.NoError(t, taste.Standalone{Taste: app}.Start())
}
