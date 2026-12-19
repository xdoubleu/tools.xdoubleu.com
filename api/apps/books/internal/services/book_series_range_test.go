//nolint:testpackage // testing unexported service helpers
package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/internal/models"
	"tools.xdoubleu.com/apps/books/pkg/hardcover"
)

func omnibus(to float64, status string) models.UserBook {
	ub := withStatus(ownedInSeries("The Ultimate Guide", fptr(1)), status)
	ub.Book.Series.PositionEnd = fptr(to)
	return ub
}

func TestListSeries_OmnibusCoversVolumes(t *testing.T) {
	svc := seriesService(
		[]models.UserBook{omnibus(2, models.StatusRead)},
		discworldHC(), newSeriesStore(),
	)

	got := onlySeries(t, svc)
	assert.Equal(t, SeriesInProgress, got.State)
	require.NotNil(t, got.Next)
	assert.Equal(t, "Three", got.Next.Title)
	assert.InDelta(t, 3, *got.Next.Position, 0)
}

func TestListSeries_OmnibusFinishesSeries(t *testing.T) {
	svc := seriesService(
		[]models.UserBook{omnibus(3, models.StatusRead)},
		discworldHC(), newSeriesStore(),
	)
	got := onlySeries(t, svc)
	assert.Equal(t, SeriesFinished, got.State)
	assert.Nil(t, got.Next)
}

func TestGetSeries_CoveredVolumesLinkTheOmnibus(t *testing.T) {
	svc := seriesService(
		[]models.UserBook{omnibus(2, models.StatusToRead)},
		discworldHC(), newSeriesStore(),
	)
	view, err := svc.GetSeries(t.Context(), "u", "Discworld")
	require.NoError(t, err)
	require.Len(t, view.Entries, 3)

	assert.NotNil(t, view.Entries[0].UserBook)
	assert.Nil(t, view.Entries[0].CoveredBy)
	assert.Nil(t, view.Entries[1].UserBook)
	require.NotNil(t, view.Entries[1].CoveredBy)
	assert.Equal(t, "The Ultimate Guide", view.Entries[1].CoveredBy.Book.Title)
	assert.Nil(t, view.Entries[2].CoveredBy)
}

func TestListSeries_ReadingOmnibusStaysNext(t *testing.T) {
	svc := seriesService(
		[]models.UserBook{omnibus(2, models.StatusReading)},
		discworldHC(), newSeriesStore(),
	)
	got := onlySeries(t, svc)
	require.NotNil(t, got.Next)
	assert.Equal(t, "The Ultimate Guide", got.Next.Title)
	assert.True(t, got.Next.Owned)
}

func TestBookSeries_CoversAndVolumeCount(t *testing.T) {
	s := &models.BookSeries{
		Name: "H", Position: fptr(1), PositionEnd: fptr(5), Total: nil,
	}
	assert.True(t, s.Covers(1))
	assert.True(t, s.Covers(5))
	assert.False(t, s.Covers(6))
	assert.False(t, s.Covers(0))
	assert.Equal(t, 5, s.VolumeCount())

	single := &models.BookSeries{
		Name: "H", Position: fptr(2), PositionEnd: nil, Total: nil,
	}
	assert.True(t, single.Covers(2))
	assert.False(t, single.Covers(3))
	assert.Equal(t, 1, single.VolumeCount())

	var none *models.BookSeries
	assert.False(t, none.Covers(1))
	assert.Equal(t, 1, none.VolumeCount())
}

func TestDetectCoveredEnd(t *testing.T) {
	first := &models.BookSeries{
		Name: "H", Position: fptr(1), PositionEnd: nil, Total: nil,
	}
	noPosition := &models.BookSeries{
		Name: "H", Position: nil, PositionEnd: nil, Total: nil,
	}
	for _, tc := range []struct {
		name   string
		series *models.BookSeries
		texts  []string
		want   *float64
	}{
		{"title span", first, []string{"Omnibus: Books 1-5"}, fptr(5)},
		{"description span", first, []string{"", "Volumes 1 to 3 in one"}, fptr(3)},
		{"en dash", first, []string{"books 1–4"}, fptr(4)},
		{"starts elsewhere", first, []string{"Books 2-5"}, nil},
		{"no span", first, []string{"The Ultimate Guide"}, nil},
		{"absurd span", first, []string{"Parts 1-300"}, nil},
		{"no position", noPosition, []string{"Books 1-5"}, nil},
		{"no series", nil, []string{"Books 1-5"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, detectCoveredEnd(tc.series, tc.texts...))
		})
	}
}

func TestExternalToBook_DetectsOmnibusRange(t *testing.T) {
	got := externalToBook(SourceProposal{ //nolint:exhaustruct // partial
		Title:          "The Ultimate Guide",
		Description:    "All of books 1-5 in one volume.",
		SeriesName:     "Guide",
		SeriesPosition: fptr(1),
	})
	require.NotNil(t, got.Series)
	assert.Equal(t, fptr(5), got.Series.PositionEnd)

	plain := externalToBook(SourceProposal{ //nolint:exhaustruct // partial
		Title:          "The Ultimate Guide",
		SeriesName:     "Guide",
		SeriesPosition: fptr(1),
	})
	assert.Nil(t, plain.Series.PositionEnd)
}

func hitchhikersHC() *fakeHCClient {
	return &fakeHCClient{ //nolint:exhaustruct // partial
		series: &hardcover.Series{
			Name:  "Discworld",
			Total: iptr(6),
			Books: []hardcover.SeriesBook{
				volume(0, "Don't Panic"),
				volume(0.5, "Autostoperski vodič kroz galaksiju"),
				volume(1, "The Hitchhiker's Guide to the Galaxy"),
				volume(2, "The Restaurant at the End of the Universe"),
				volume(3, "Life, the Universe and Everything"),
				volume(4, "So Long, and Thanks for All the Fish"),
				volume(4.5, "Young Zaphod Plays It Safe"),
				volume(5, "Mostly Harmless"),
				volume(6, "And Another Thing…"),
			},
		},
	}
}

func hitchhikersOmnibus(desc string) models.UserBook {
	ub := withStatus(
		ownedInSeries("The Ultimate Hitchhiker's Guide to the Galaxy", fptr(1)),
		models.StatusRead,
	)
	ub.Book.Description = &desc
	return ub
}

const hitchhikersContents = "Five novels in one. Contains: The Hitchhiker's Guide to " +
	"the Galaxy; The Restaurant at the End of the Universe; Life, the Universe " +
	"and Everything; So Long, and Thanks for All the Fish; Mostly Harmless."

func TestGetSeries_ContentsListSetsCoveredRange(t *testing.T) {
	svc := seriesService(
		[]models.UserBook{hitchhikersOmnibus(hitchhikersContents)},
		hitchhikersHC(), newSeriesStore(),
	)
	view, err := svc.GetSeries(t.Context(), "u", "Discworld")
	require.NoError(t, err)
	require.Len(t, view.Entries, 6, "no companion, translation or novella")
	for i, e := range view.Entries {
		assert.InDelta(t, float64(i+1), *e.Position, 0)
		if i > 0 && i < 5 {
			require.NotNil(t, e.CoveredBy)
		}
	}

	got := onlySeries(t, svc)
	assert.Equal(t, SeriesInProgress, got.State)
	require.NotNil(t, got.Next)
	assert.Equal(t, "And Another Thing…", got.Next.Title)
	assert.InDelta(t, 6, *got.Next.Position, 0)
}

func TestDetectContentsEnd(t *testing.T) {
	vols := hitchhikersHC().series.Books
	one := &models.BookSeries{Position: fptr(1)} //nolint:exhaustruct // partial

	later := &models.BookSeries{Position: fptr(2)} //nolint:exhaustruct // partial
	noPos := &models.BookSeries{}                  //nolint:exhaustruct // partial
	plain := "The Hitchhiker's Guide to the Galaxy and Mostly Harmless"
	gap := "Contains: The Hitchhiker's Guide to the Galaxy, Mostly Harmless"
	for name, tc := range map[string]struct {
		series *models.BookSeries
		desc   string
		want   *float64
	}{
		"full list":    {one, hitchhikersContents, fptr(5)},
		"no marker":    {one, plain, nil},
		"one title":    {one, "Contains: Mostly Harmless", nil},
		"gap":          {one, gap, nil},
		"starts later": {later, hitchhikersContents, fptr(5)},
		"no position":  {noPos, hitchhikersContents, nil},
		"nil series":   {nil, hitchhikersContents, nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := detectContentsEnd(tc.series, tc.desc, mainVolumes(vols))
			if tc.want == nil {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.InDelta(t, *tc.want, *got, 0)
		})
	}
}

func TestMainVolumes(t *testing.T) {
	got := mainVolumes(hitchhikersHC().series.Books)
	require.Len(t, got, 6)
	assert.InDelta(t, 1, got[0].Position, 0)
}
