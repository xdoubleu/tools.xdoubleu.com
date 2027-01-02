package learningpaths_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
)

const description = "openapi.yaml"

// TestDescription keeps the committed description, which the web's types come
// from, equal to the routes. UPDATE_OPENAPI=1 rewrites it.
func TestDescription(t *testing.T) {
	got, err := learningpaths.NewStandalone(
		context.Background(), sharedmocks.NewMockedAuthService(userID),
		logging.NewNopLogger(), testDB,
		//nolint:exhaustruct // only the routes are described
		config.Config{},
		//nolint:exhaustruct // the routes are the same
		learningpaths.Elsewhere{},
	).Describe()
	require.NoError(t, err)
	if os.Getenv("UPDATE_OPENAPI") != "" {
		require.NoError(t, os.WriteFile(description, got, 0o600))
	}

	want, err := os.ReadFile(description)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got), "run make openapi")
}
