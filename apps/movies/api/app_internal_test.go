package movies

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/common/api/kit/logging"
	"tools.xdoubleu.com/common/api/testhelper"
)

func TestNewTMDBClient_OnlyWithKey(t *testing.T) {
	cfg := testhelper.NewTestConfig()

	cfg.TMDBAPIKey = ""
	assert.Nil(t, newTMDBClient(logging.NewNopLogger(), cfg))

	cfg.TMDBAPIKey = "token"
	assert.NotNil(t, newTMDBClient(logging.NewNopLogger(), cfg))
}
