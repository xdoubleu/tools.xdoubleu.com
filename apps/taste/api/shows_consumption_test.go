package taste_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tastehttp "tools.xdoubleu.com/apps/taste/api/inbound/http"
	"tools.xdoubleu.com/apps/taste/api/internal/tastetest"
	"tools.xdoubleu.com/platform/api/consumption"
)

func TestShowsFeedPodcastsConsumption(t *testing.T) {
	const uid = "taste-shows-consumption-test-user"
	_, c := showsClient(t, uid, tastetest.FakeITunes{})
	addShow(t, c, 1)

	resp := readAPI[tastehttp.Events](c, "/events?domain=podcasts")
	require.Len(t, resp.Events, 1)
	e := resp.Events[0]
	assert.Equal(t, string(consumption.DomainPodcasts), e.Domain)
	assert.NotEmpty(t, e.ItemID)
	assert.Equal(t, "Hardcore History", e.Title)
	assert.Equal(t, "Dan Carlin", e.Creator)
	assert.Equal(t, int(consumption.StrongPositive), e.Signal)
}

func TestShowsOutsideSharedScope(t *testing.T) {
	const uid = "taste-shows-shared-test-user"
	_, c := showsClient(t, uid, tastetest.FakeITunes{})
	addShow(t, c, 1)

	resp := readAPI[tastehttp.Events](c, "/events?domain=podcasts&list=family")
	assert.Empty(t, resp.Events)
}
