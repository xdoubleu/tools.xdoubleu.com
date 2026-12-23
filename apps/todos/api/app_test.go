package todos_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	todos "tools.xdoubleu.com/apps/todos/api"
	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
)

//nolint:gochecknoglobals //needed for tests
var testApp *todos.Todos

func TestMain(m *testing.M) {
	testApp, _ = todostest.New()
	os.Exit(m.Run())
}

func TestNames(t *testing.T) {
	assert.Equal(t, "todos", testApp.GetName())
	assert.Equal(t, "Todos", testApp.GetDisplayName())
	assert.NoError(t, testApp.Start())
}
