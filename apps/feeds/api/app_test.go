package feeds_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
)

func TestMain(m *testing.M) {
	feedstest.Setup()
	os.Exit(m.Run())
}

func TestGetDisplayName(t *testing.T) {
	assert.Equal(t, "Feeds", feedstest.App.GetDisplayName())
}

func TestGetName(t *testing.T) {
	assert.Equal(t, "feeds", feedstest.App.GetName())
}

func TestStart(t *testing.T) {
	assert.NoError(t, feedstest.App.Start())
}
