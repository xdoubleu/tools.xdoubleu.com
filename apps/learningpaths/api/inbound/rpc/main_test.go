package rpc_test

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/google/uuid"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/learningpathstest"
	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/config"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
)

//nolint:gochecknoglobals //needed for tests
var testApp *learningpaths.LearningPaths

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

//nolint:gochecknoglobals //needed for tests
var testCfg config.Config

const userID = learningpathstest.UserID

func TestMain(m *testing.M) {
	testCfg = learningpathstest.Config()
	testApp, testDB = learningpathstest.New(emptyLibrary{}, nil)
	os.Exit(m.Run())
}

func getRoutes() http.Handler {
	return gatetest.BuildMux(testApp)
}

func newCtx() context.Context {
	return learningpathstest.WithUser(
		context.Background(),
		&shareddomain.User{ID: userID}, //nolint:exhaustruct // only ID needed
	)
}

// emptyLibrary is a books app with no books.
type emptyLibrary struct{}

func (emptyLibrary) GetLibraryBook(
	context.Context, string, uuid.UUID,
) (*learningpaths.LinkedBook, error) {
	return nil, database.ErrResourceNotFound
}

func (emptyLibrary) EnsureLibraryBook(
	context.Context, string, string, string, string,
) (uuid.UUID, error) {
	return uuid.Nil, learningpaths.ErrExternalBookNotFound
}
