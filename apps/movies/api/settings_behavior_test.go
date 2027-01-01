//nolint:exhaustruct // sparse filters
package movies_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
)

func TestSettings_SaveSortsAndDeduplicates(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	other := newKeepingClient(t, otherUserID, fakeTMDB{})
	assert.Empty(t, getServices(t, c))

	assert.Equal(t, []int64{8, 119}, setServices(t, c, 119, 8, 119))
	assert.Equal(t, []int64{8, 119}, getServices(t, c))
	assert.Empty(t, getServices(t, other), "services are per user")

	assert.Empty(t, setServices(t, c))
	assert.Empty(t, getServices(t, c))
}

func TestSettings_RejectsInvalidProviderIDs(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})

	for _, id := range []int64{0, -1, 1 << 40} {
		_, err := c.svc.SetSettings(
			c.t.Context(), c.owner(false), []int64{8, id},
		)
		requireBadRequest(t, err)
	}
	assert.Empty(t, getServices(t, c))
}

// countingTMDB counts provider list fetches; once broken, they fail.
type countingTMDB struct {
	fakeTMDB
	calls  *atomic.Int32
	broken *atomic.Bool
}

func (f countingTMDB) ListRegionProviders(
	ctx context.Context,
) ([]services.CatalogRegionProvider, error) {
	f.calls.Add(1)
	if f.broken.Load() {
		return nil, assert.AnError
	}
	return f.fakeTMDB.ListRegionProviders(ctx)
}

func availableProviders(
	t *testing.T,
	c *movieClient,
) ([]services.CatalogRegionProvider, error) {
	t.Helper()
	return c.svc.AvailableProviders(c.t.Context())
}

func TestAvailableProviders_Cached(t *testing.T) {
	counting := countingTMDB{
		fakeTMDB: fakeTMDB{}, calls: &atomic.Int32{}, broken: &atomic.Bool{},
	}
	c := newClient(t, userID, counting)

	got, err := availableProviders(t, c)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "Netflix", got[0].Name)
	assert.Equal(t, int64(8), got[0].ID)
	assert.Equal(t, "/netflix.jpg", got[0].LogoPath)

	_, err = availableProviders(t, c)
	require.NoError(t, err)
	assert.Equal(t, int32(1), counting.calls.Load(), "the list is cached")
}

func TestAvailableProviders_WithoutTMDB(t *testing.T) {
	c := newClient(t, userID, nil)

	_, err := availableProviders(t, c)

	assert.ErrorIs(t, err, services.ErrNotConfigured)
}

func TestListBacklog_OnMyServices(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	add(t, c, "movie", 603, "want")    // Netflix + Prime stream, Apple TV rent
	add(t, c, "movie", 129, "want")    // no providers
	add(t, c, "series", 70523, "want") // ads only
	onMine := domain.ListFilter{OnMyServices: true}

	assert.Empty(t, list(t, c, false, onMine), "no services picked yet")

	setServices(t, c, 8)
	assert.Equal(t, []string{"The Matrix"}, list(t, c, false, onMine))
	entries, _ := listEntries(t, c, false, domain.ListFilter{})
	flags := map[string]bool{}
	for _, e := range entries {
		flags[e.Title.Title] = e.OnMyServices
	}
	assert.Equal(t, map[string]bool{
		"The Matrix": true, "Spirited Away": false, "Dark": false,
	}, flags)

	setServices(t, c, 350)
	assert.Empty(t, list(t, c, false, onMine), "rent doesn't count")

	setServices(t, c, 99)
	assert.Equal(t, []string{"Dark"}, list(t, c, false, onMine), "ads count")
}

func TestListBacklog_OnMyServicesIsPerUser(t *testing.T) {
	mine := newClient(t, userID, fakeTMDB{})
	add(t, mine, "movie", 603, "want")
	theirs := newKeepingClient(t, otherUserID, fakeTMDB{})
	add(t, theirs, "movie", 603, "want")

	setServices(t, mine, 8)

	onMine := domain.ListFilter{OnMyServices: true}
	assert.Equal(t, []string{"The Matrix"}, list(t, mine, false, onMine))
	assert.Empty(t, list(t, theirs, false, onMine))
}

func TestGetTitle_MarksProvidersOnMyServices(t *testing.T) {
	c := newClient(t, userID, fakeTMDB{})
	e := add(t, c, "movie", 603, "want")
	setServices(t, c, 8, 350)

	got := getTitle(t, c, e.ID.String())
	mine := map[string]bool{}
	for _, p := range got.Providers {
		mine[p.Name] = p.Mine
	}

	assert.Equal(t, map[string]bool{
		"Netflix": true, "Prime Video": false, "Apple TV": false,
	}, mine, "only streaming offers on picked services, not rent")
}
