//nolint:testpackage // testing unexported service helpers
package services

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/internal/models"
	"tools.xdoubleu.com/internal/kit/logging"
)

func TestSplitSeriesTitle(t *testing.T) {
	for _, tc := range []struct {
		in, title, series string
		pos               float64
	}{
		{"Annihilation (Southern Reach, #1)", "Annihilation", "Southern Reach", 1},
		{"Stranger Planet (Strange Planet, #2)", "Stranger Planet", "Strange Planet", 2},
		{"Dune (Dune #1)", "Dune", "Dune", 1},
		{"I, Robot (Robot, #0.1)", "I, Robot", "Robot", 0.1},
	} {
		title, hint := splitSeriesTitle(tc.in)
		assert.Equal(t, tc.title, title)
		require.NotNil(t, hint, tc.in)
		assert.Equal(t, tc.series, hint.Name)
		assert.InDelta(t, tc.pos, *hint.Position, 0)
	}

	for _, in := range []string{
		"Dune", "Title (Part 1)", "(Series, #1)", "Tom (2020, #x)",
	} {
		title, hint := splitSeriesTitle(in)
		assert.Equal(t, in, title)
		assert.Nil(t, hint)
	}
}

//nolint:exhaustruct // partial proposals and series
func TestChooseSeries(t *testing.T) {
	alts := []models.BookSeries{
		{Name: "Dune Universe (Chronological)", Position: fptr(21), Total: iptr(40)},
		{Name: "Dune", Position: fptr(1), Total: iptr(6)},
	}
	p := SourceProposal{
		SeriesName: alts[0].Name, SeriesPosition: fptr(21), SeriesAlts: alts,
	}
	hint := &models.BookSeries{Name: "dune", Position: fptr(1)}

	assert.Equal(t, "Dune", chooseSeries(p, hint).Name)
	assert.Equal(t, 6, *chooseSeries(p, hint).Total)
	assert.Equal(t, alts[0].Name, chooseSeries(p, nil).Name)
	assert.Equal(t, alts[0].Name,
		chooseSeries(p, &models.BookSeries{Name: "Other"}).Name)

	lotr := SourceProposal{
		SeriesAlts: []models.BookSeries{{Name: "The Lord of the Rings"}},
	}
	assert.Equal(t, "The Lord of the Rings",
		chooseSeries(lotr, &models.BookSeries{Name: "Lord of the Rings!"}).Name)

	hinted := chooseSeries(SourceProposal{}, &models.BookSeries{Name: "Strange Planet"})
	assert.Equal(t, "Strange Planet", hinted.Name)
	assert.Nil(t, chooseSeries(SourceProposal{}, nil))
}

func TestIsPublisherCollection(t *testing.T) {
	for name, want := range map[string]bool{
		"Dune Universe (Chronological)":   true,
		"Enderverse: Publication Order":   true,
		"Addison-Wesley Signature Series": true,
		"Oxford Bookworms Collection":     true,
		"Discworld":                       false,
		"Hercule Poirot":                  false,
	} {
		assert.Equal(t, want, isPublisherCollection(name, nil), name)
	}
	assert.True(t, isPublisherCollection("Library of America", iptr(389)))
	assert.False(t, isPublisherCollection("Discworld", iptr(41)))
}

func TestSyncSeries_StripsTitleAndUsesHint(t *testing.T) {
	id := uuid.New()
	book := models.Book{ //nolint:exhaustruct // partial
		ID: id, Title: "Stranger Planet (Strange Planet, #2)",
	}
	repo := &fakeBooksResync{} //nolint:exhaustruct // partial
	svc := &BookService{       //nolint:exhaustruct // partial
		logger: logging.NewNopLogger(), resync: fakeResyncStores(repo),
	}

	_, err := svc.syncSeries(context.Background(), book, nil)
	require.NoError(t, err)
	assert.Equal(t, "Stranger Planet", repo.titleSet[id])
	assert.Equal(t, "Strange Planet", repo.seriesSet[id].Name)
}

//nolint:exhaustruct // partial proposals and series
func TestSyncSeries_ReplacesHardcoverPickKeepsHandTyped(t *testing.T) {
	isbn := "9780441172719"
	alts := []models.BookSeries{
		{Name: "Dune Universe (Chronological)", Position: fptr(21)},
		{Name: "Dune", Position: fptr(1), Total: iptr(6)},
	}
	proposal := SourceProposal{
		Source: "hardcover", ISBN13: isbn, SeriesName: alts[1].Name,
		SeriesPosition: fptr(1), SeriesAlts: alts,
	}
	for _, tc := range []struct {
		name    string
		current *models.BookSeries
		want    string
	}{
		{"hardcover pick", seriesAt("Dune Universe (Chronological)", fptr(21)), "Dune"},
		{"hand typed", seriesAt("My Dune Shelf", nil), ""},
		{"already right", seriesAt("Dune", fptr(1)), ""},
	} {
		id := uuid.New()
		book := models.Book{ //nolint:exhaustruct // partial
			ID: id, Title: "Dune", ISBN13: &isbn, Series: tc.current,
		}
		repo := &fakeBooksResync{} //nolint:exhaustruct // partial
		svc := &BookService{       //nolint:exhaustruct // partial
			logger: logging.NewNopLogger(), resync: fakeResyncStores(repo),
		}
		_, err := svc.syncSeries(
			context.Background(), book, []SourceProposal{proposal})
		require.NoError(t, err)
		if tc.want == "" {
			assert.Empty(t, repo.seriesSet, tc.name)
			continue
		}
		assert.Equal(t, tc.want, repo.seriesSet[id].Name, tc.name)
	}
}

//nolint:exhaustruct // partial proposals and series
func TestExternalToBook_StripsSuffixAndKeepsHardcoverSeries(t *testing.T) {
	got := externalToBook(SourceProposal{ //nolint:exhaustruct // partial
		Title:      "Dune (Dune, #1)",
		SeriesName: "Dune Universe (Chronological)",
		SeriesAlts: []models.BookSeries{
			{Name: "Dune Universe (Chronological)", Position: fptr(21)},
			{Name: "Dune", Position: fptr(1)},
		},
	})
	assert.Equal(t, "Dune", got.Title)
	assert.Equal(t, "Dune", got.Series.Name)

	hintOnly := externalToBook(
		SourceProposal{Title: "Stranger Planet (Strange Planet, #2)"},
	)
	assert.Equal(t, "Stranger Planet", hintOnly.Title)
	assert.Equal(t, "Strange Planet", hintOnly.Series.Name)
}
