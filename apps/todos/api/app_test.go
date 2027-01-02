package todos_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	todos "tools.xdoubleu.com/apps/todos/api"
	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/service"
)

//nolint:gochecknoglobals //needed for tests
var testApp *todos.Todos

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

func TestMain(m *testing.M) {
	testApp, testDB = todostest.New()
	os.Exit(m.Run())
}

func TestNames(t *testing.T) {
	assert.Equal(t, "todos", testApp.GetName())
	assert.Equal(t, "Todos", testApp.GetDisplayName())
	assert.NoError(t, testApp.Start())
	assert.Implements(t, (*service.Asked)(nil), testApp)
}
