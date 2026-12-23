package movies

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
	"tools.xdoubleu.com/apps/movies/api/internal/domain"
)

func TestBacklogItem(t *testing.T) {
	release := time.Date(2021, 10, 22, 0, 0, 0, 0, time.UTC)
	added := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

	//nolint:exhaustruct // only what backlogItem reads
	movie := domain.Entry{
		AddedAt: added,
		Title: domain.Title{
			MediaType: "movie", TMDBID: 438631, Title: "Dune", ReleaseDate: &release,
		},
	}
	got := backlogItem("movies", movie)
	assert.Equal(t, consumption.DomainMovies, got.Domain)
	assert.Equal(t, "movie:438631", got.ItemID)
	assert.Equal(t, 2021, got.Year)
	assert.Equal(t, added, got.AddedAt)

	//nolint:exhaustruct // only what backlogItem reads
	series := domain.Entry{Title: domain.Title{MediaType: "series", TMDBID: 1}}
	got = backlogItem("movies", series)
	assert.Equal(t, consumption.DomainSeries, got.Domain)
	assert.Zero(t, got.Year)
}
