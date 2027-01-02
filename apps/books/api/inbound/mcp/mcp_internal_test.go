//nolint:exhaustruct // sparse fixtures
package mcp

import (
	"encoding/json"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/apps/books/api/internal/services/kobodevices"
)

func TestLibraryFromEncodesEmptyArraysAsLists(t *testing.T) {
	raw, err := json.Marshal(&getLibraryResponse{
		Library: libraryFrom(services.LibraryView{}, ""),
	})
	require.NoError(t, err)
	assert.JSONEq(t,
		`{"library":{"reading":[],"wishlist":[],"finished":[],"shelves":[]}}`,
		string(raw))
}

func TestReadingStateFromOmitsOptionalFields(t *testing.T) {
	raw, err := json.Marshal(&getReadingStateResponse{})
	require.NoError(t, err)
	assert.JSONEq(t, `{}`, string(raw))
}

func TestKoboLogEntryFromSanitizesUTF8(t *testing.T) {
	got := koboLogEntryFrom(kobodevices.LogEntry{
		Time:         time.Now(),
		Method:       "GET",
		Path:         "/v1/library/sync",
		RequestBody:  string([]byte{0xff}),
		ResponseBody: string([]byte{0xfe}),
		RequestHeaders: map[string]string{
			"x-test": string([]byte{0xfd}),
		},
	})
	assert.True(t, utf8.ValidString(got.RequestBody))
	assert.True(t, utf8.ValidString(got.ResponseBody))
	assert.True(t, utf8.ValidString(got.RequestHeaders["x-test"]))
}

func TestBookFromCoverURLUsesBooksPrefixAndVersion(t *testing.T) {
	cover := "https://openlibrary.org/cover.jpg"
	id := uuid.New()
	got := bookFrom(&domain.Book{ //nolint:exhaustruct // optional fields omitted
		ID: id, Title: "Some Book", CoverURL: &cover,
	}, "http://api.test")
	assert.Regexp(t,
		"^http://api.test/books/api/cover/"+id.String()+`\?v=[0-9a-f]{8}$`,
		got.CoverURL)

	jsonBook, err := json.Marshal(got)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(jsonBook, &decoded))
	assert.Equal(t, id.String(), decoded["id"])
	assert.Equal(t, []any{}, decoded["authors"])
}

func TestReconcileOwnDigitalTag(t *testing.T) {
	assert.Equal(t, []string{"fantasy"},
		reconcileOwnDigitalTag([]string{"fantasy", domain.TagOwnDigital}, nil))
	assert.ElementsMatch(t, []string{"fantasy", domain.TagOwnDigital},
		reconcileOwnDigitalTag([]string{"fantasy"}, []string{"pdf"}))
	assert.Equal(t, []string{domain.TagOwnDigital},
		reconcileOwnDigitalTag([]string{domain.TagOwnDigital}, []string{"epub"}))
	assert.Equal(t, []string{"fantasy"},
		reconcileOwnDigitalTag([]string{"fantasy"}, nil))
}

func TestSearchLibraryPage(t *testing.T) {
	limit, offset := searchLibraryPage(0)
	assert.EqualValues(t, 20, limit)
	assert.EqualValues(t, 0, offset)
	limit, offset = searchLibraryPage(3)
	assert.EqualValues(t, 20, limit)
	assert.EqualValues(t, 40, offset)
}

func TestUserBookFromCarriesFileVersions(t *testing.T) {
	versions := map[string]string{domain.FileFormatEPUB: "file-id:0"}
	book := userBookFrom(domain.UserBook{ //nolint:exhaustruct // optional fields omitted
		ID: uuid.New(), BookID: uuid.New(),
		Formats: []string{domain.FileFormatEPUB}, FileVersions: versions,
	}, "http://api.test")
	assert.Equal(t, versions, book.FileVersions)
	assert.Equal(t, []string{domain.FileFormatEPUB}, book.Formats)
}

func TestSourceStatsFromSeriesComparisonCounts(t *testing.T) {
	one := []domain.SeriesSources{{}}
	got := sourceStatsFrom(&services.SourceStats{}, &services.SeriesComparison{
		Agree: one, Disagree: append(one, one...),
		HardcoverOnly: nil, WikidataOnly: one, Unchecked: 5,
	})
	assert.Equal(t, 1, got.SeriesComparison.Agree)
	assert.Equal(t, 2, got.SeriesComparison.Disagree)
	assert.Equal(t, 0, got.SeriesComparison.HardcoverOnly)
	assert.Equal(t, 1, got.SeriesComparison.WikidataOnly)
	assert.Equal(t, 5, got.SeriesComparison.Unchecked)
}
