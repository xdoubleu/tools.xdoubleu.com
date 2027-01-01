//nolint:exhaustruct // sparse fixtures
package mcp

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
)

func TestEntryAndSearchMappers(t *testing.T) {
	id := uuid.New()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	runtime, seasons, rating, watched := 120, 3, 4, at
	status := "available"
	entry := entryFrom(&domain.Entry{
		ID: id, UserID: "u", Status: domain.StatusWatched,
		Title: domain.Title{
			MediaType: domain.MediaTypeMovie, TMDBID: 1, Title: "Film",
			OriginalTitle: "Orig", ReleaseDate: &at, PosterPath: "/p",
			Genres: []string{"Drama"}, Runtime: &runtime, SeasonCount: &seasons,
		},
		HasNewSeason: true, OnMyServices: true, Rating: &rating,
		WatchedAt: []*time.Time{&watched, nil}, AddedAt: at, UpdatedAt: at,
	})
	assert.Equal(t, id.String(), entry.ID)
	assert.Equal(t, at.Format(time.DateOnly), entry.ReleaseDate)
	assert.Equal(t, 120, *entry.Runtime)
	assert.Equal(t, 3, *entry.SeasonCount)
	assert.Equal(t, 4, *entry.Rating)
	assert.Equal(t, []string{at.Format(time.RFC3339), ""}, entry.WatchedAt)

	plain := entryFrom(&domain.Entry{ID: id, AddedAt: at, UpdatedAt: at})
	assert.Equal(t, []string{}, plain.Genres)
	assert.Nil(t, plain.Runtime)
	assert.Nil(t, plain.Rating)

	entries := entriesFrom([]domain.Entry{*entryFromDomain(id, at)})
	require.Len(t, entries, 1)

	results := searchResultsFrom([]domain.SearchResult{{
		Title: domain.Title{
			MediaType: domain.MediaTypeMovie, TMDBID: 1, Title: "Film",
			ReleaseDate: &at, PosterPath: "/p",
		},
		Status: &status,
	}})
	require.Len(t, results, 1)
	assert.Equal(t, status, *results[0].Status)
	assert.Equal(t, at.Format(time.DateOnly), results[0].ReleaseDate)

	providers := offersFrom([]domain.Provider{
		{ID: 1, Name: "Netflix", OfferType: "flatrate", Mine: true},
		{ID: 2, Name: "Other", OfferType: "flatrate"},
		{ID: 3, Name: "Rent", OfferType: "rent"},
	})
	require.Len(t, providers, 2)
	assert.Len(t, providers[0].Providers, 2)
	assert.True(t, providers[0].Providers[0].Mine)
	assert.Equal(t, "rent", providers[1].OfferType)
	assert.Empty(t, offersFrom(nil))
}

func entryFromDomain(id uuid.UUID, at time.Time) *domain.Entry {
	return &domain.Entry{
		ID: id, AddedAt: at, UpdatedAt: at,
		Title: domain.Title{Title: "Other"},
	}
}
