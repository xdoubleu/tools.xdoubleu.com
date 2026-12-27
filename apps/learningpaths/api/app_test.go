package learningpaths_test

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	books "tools.xdoubleu.com/apps/books/api"
	"tools.xdoubleu.com/apps/books/api/bookstest"
	feeds "tools.xdoubleu.com/apps/feeds/api"
	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/learningpathstest"
	"tools.xdoubleu.com/cmd/wiring"
	"tools.xdoubleu.com/kit/api/crypto"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/account"
	"tools.xdoubleu.com/platform/api/config"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	"tools.xdoubleu.com/platform/api/mailer"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/notifications"
	"tools.xdoubleu.com/platform/api/testhelper"
)

//nolint:gochecknoglobals //needed for tests
var (
	testApp   *learningpaths.LearningPaths
	testBooks *books.Books
	testFeeds *feeds.Feeds
	testDB    postgres.DB
	testCfg   config.Config
	userID    = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"
)

func TestMain(m *testing.M) {
	testCfg = testhelper.NewTestConfig()
	testCfg.EmailInboundDomain = "mail.example.com"

	postgresDB := testhelper.ConnectTestDB(testCfg.DBDsn)
	testDB = postgresDB

	auth := sharedmocks.NewMockedAuthService(userID)
	logger := logging.NewNopLogger()

	testSealer, err := crypto.New(testCfg.EncryptionKey)
	if err != nil {
		panic(err)
	}

	testBooks = books.NewInner(
		context.Background(),
		auth,
		logger,
		testCfg,
		postgresDB,
		books.Clients{
			Wikidata:         nil,
			UniCat:           nil,
			Hardcover:        nil,
			ObjectStore:      bookstest.NewObjectStore(),
			WebFetch:         sharedmocks.NewMockWebFetchClient(),
			KoboStoreBaseURL: "",
			PublicAPIBaseURL: "",
		},
	)
	if err = testBooks.ApplyMigrations(context.Background(), postgresDB); err != nil {
		panic(err)
	}

	testFeeds = feeds.NewInner(
		context.Background(),
		auth,
		logger,
		testCfg,
		postgresDB,
		sharedmocks.NewMockWebFetchClient(),
		notifications.New(
			context.Background(),
			logger,
			mailer.New("", "", ""),
		),
		account.NewAppUsersRepository(postgresDB),
	)
	if err = testFeeds.ApplyMigrations(context.Background(), postgresDB); err != nil {
		panic(err)
	}

	testApp = learningpaths.New(
		context.Background(),
		auth,
		logger,
		testCfg,
		postgresDB,
		testSealer,
		wiring.LearningBooks(testBooks),
		wiring.LearningFeeds(testFeeds),
	)

	// Drop the schema so the rewritten migration is applied from scratch.
	if _, err = postgresDB.Exec(
		context.Background(),
		"DROP SCHEMA IF EXISTS learningpaths CASCADE",
	); err != nil {
		panic(err)
	}

	if err = testApp.ApplyMigrations(context.Background(), postgresDB); err != nil {
		panic(err)
	}

	os.Exit(m.Run())
}

func getRoutes() http.Handler {
	return gatetest.BuildMux(testApp)
}

func TestGetDisplayName(t *testing.T) {
	assert.Equal(t, "Learning Paths", testApp.GetDisplayName())
}

func newCtx() context.Context {
	return learningpathstest.WithUser(
		context.Background(),
		&shareddomain.User{ID: userID}, //nolint:exhaustruct // only ID needed
	)
}
