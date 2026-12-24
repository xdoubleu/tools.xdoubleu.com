package books_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	books "tools.xdoubleu.com/apps/books/api"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/objectstore"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
)

// TestNew_ReturnsApp covers the production New constructor that wires real
// UniCat / Hardcover / R2 clients.
func TestNew_ReturnsApp(t *testing.T) {
	bl := books.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		testApp.Logger,
		testCfg,
		testDB,
	)
	require.NotNil(t, bl)
}

// TestStart_RegistersJobs covers Start registering the resync job and topics.
func TestStart_RegistersJobs(t *testing.T) {
	bl := books.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		testApp.Logger,
		testCfg,
		testDB,
		books.Clients{
			Wikidata:         nil,
			UniCat:           nil,
			WebFetch:         nil,
			Hardcover:        nil,
			ObjectStore:      objectstore.NewFake(),
			KoboStoreBaseURL: "",
			PublicAPIBaseURL: "",
		},
	)
	require.NotNil(t, bl)
	err := bl.Start()
	require.NoError(t, err)
}

// TestStartWorkers_RegistersHeavyJobs: the workers role registers the jobs
// Start leaves out, so both can share one job queue's ID space.
func TestStartWorkers_RegistersHeavyJobs(t *testing.T) {
	bl := books.NewInner(
		context.Background(),
		sharedmocks.NewMockedAuthService(userID),
		testApp.Logger,
		testCfg,
		testDB,
		books.Clients{
			Wikidata:         nil,
			UniCat:           nil,
			WebFetch:         nil,
			Hardcover:        nil,
			ObjectStore:      objectstore.NewFake(),
			KoboStoreBaseURL: "",
			PublicAPIBaseURL: "",
		},
	)
	require.NoError(t, bl.StartWorkers())
	require.NoError(t, bl.Start())
}
