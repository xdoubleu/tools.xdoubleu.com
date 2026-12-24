package games

import (
	"testing"

	gamesdb "tools.xdoubleu.com/apps/games/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/games/api/internal/services"
)

// TestSeeds exposes the app's service and repository layers to this
// package's external test files. Defined in a test file, it compiles only
// into the games test binary, so production importers never see the
// internals.
type TestSeeds struct {
	a            *Games
	Services     *services.Services
	Repositories *gamesdb.Repositories
}

// TestSeeds returns the test-only handle to the app's service layer.
func (a *Games) TestSeeds() *TestSeeds {
	return &TestSeeds{
		a:            a,
		Services:     a.services,
		Repositories: a.repositories,
	}
}

// SetStore swaps the recommendations store for tests, restoring the
// previous store when the test finishes.
func (s *TestSeeds) SetStore(t *testing.T, store services.SteamCatalog) {
	t.Helper()
	old := s.a.store
	s.a.store = store
	t.Cleanup(func() { s.a.store = old })
}

// SetStoreItems swaps the hashed-asset resolver for tests, restoring the
// previous resolver when the test finishes.
func (s *TestSeeds) SetStoreItems(t *testing.T, items services.SteamWishlistClient) {
	t.Helper()
	old := s.a.storeItems
	s.a.storeItems = items
	t.Cleanup(func() { s.a.storeItems = old })
}
