package polls_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	polls "tools.xdoubleu.com/apps/polls/api"
	"tools.xdoubleu.com/apps/polls/api/internal/pollstest"
)

//nolint:gochecknoglobals //needed for tests
var testApp *polls.Polls

func TestMain(m *testing.M) {
	testApp, _ = pollstest.New()
	os.Exit(m.Run())
}

func TestNames(t *testing.T) {
	assert.Equal(t, "polls", testApp.GetName())
	assert.Equal(t, "Polls", testApp.GetDisplayName())
	assert.NoError(t, testApp.Start())
}
