//nolint:testpackage // testing unexported service helpers
package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

func omnibus(to float64, status string) domain.UserBook {
	ub := withStatus(ownedInSeries("The Ultimate Guide", fptr(1)), status)
	ub.Book.Series.PositionEnd = fptr(to)
	return ub
}

func TestListSeries_OmnibusCoversVolumes(t *testing.T) {
	svc := seriesService(
		[]domain.UserBook{omnibus(2, domain.StatusRead)},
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
		[]domain.UserBook{omnibus(3, domain.StatusRead)},
		discworldHC(), newSeriesStore(),
	)
	got := onlySeries(t, svc)
	assert.Equal(t, SeriesFinished, got.State)
	assert.Nil(t, got.Next)
}

func TestGetSeries_CoveredVolumesLinkTheOmnibus(t *testing.T) {
	svc := seriesService(
		[]domain.UserBook{omnibus(2, domain.StatusToRead)},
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
		[]domain.UserBook{omnibus(2, domain.StatusReading)},
		discworldHC(), newSeriesStore(),
	)
	got := onlySeries(t, svc)
	require.NotNil(t, got.Next)
	assert.Equal(t, "The Ultimate Guide", got.Next.Title)
	assert.True(t, got.Next.Owned)
}

func TestBookSeries_CoversAndVolumeCount(t *testing.T) {
	s := &domain.BookSeries{
		Name: "H", Position: fptr(1), PositionEnd: fptr(5), Total: nil,
	}
	assert.True(t, s.Covers(1))
	assert.True(t, s.Covers(5))
	assert.False(t, s.Covers(6))
	assert.False(t, s.Covers(0))
	assert.Equal(t, 5, s.VolumeCount())

	single := &domain.BookSeries{
		Name: "H", Position: fptr(2), PositionEnd: nil, Total: nil,
	}
	assert.True(t, single.Covers(2))
	assert.False(t, single.Covers(3))
	assert.Equal(t, 1, single.VolumeCount())

	var none *domain.BookSeries
	assert.False(t, none.Covers(1))
	assert.Equal(t, 1, none.VolumeCount())
}

func TestDetectCoveredEnd(t *testing.T) {
	first := &domain.BookSeries{
		Name: "H", Position: fptr(1), PositionEnd: nil, Total: nil,
	}
	noPosition := &domain.BookSeries{
		Name: "H", Position: nil, PositionEnd: nil, Total: nil,
	}
	for _, tc := range []struct {
		name   string
		series *domain.BookSeries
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
