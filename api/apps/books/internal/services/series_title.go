package services

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tools.xdoubleu.com/apps/books/internal/models"
	"tools.xdoubleu.com/apps/books/pkg/hardcover"
)

// titleSeriesSuffix matches the Goodreads-style "(Series, #N)" title suffix.
var titleSeriesSuffix = regexp.MustCompile(`^(.*\S) \((.+?),? #(\d+(?:\.\d+)?)\)$`)

// publisherCollection matches series names that are umbrella or reading-order
// lists or publisher imprints rather than a story series.
var publisherCollection = regexp.MustCompile(
	`(?i)\b(universe|chronological|publication order|reading order|collection|series)\b`)

// maxStorySeriesTotal is the volume count above which a series is taken to be
// a publisher collection (Library of America runs to hundreds).
const maxStorySeriesTotal = 100

// splitSeriesTitle strips a "(Series, #N)" suffix from a title and returns the
// series it named. A title without the suffix comes back unchanged with a nil
// hint.
func splitSeriesTitle(title string) (string, *models.BookSeries) {
	m := titleSeriesSuffix.FindStringSubmatch(strings.TrimSpace(title))
	if m == nil {
		return title, nil
	}
	pos, err := strconv.ParseFloat(m[3], 64)
	if err != nil {
		return title, nil
	}
	return strings.TrimSpace(m[1]), &models.BookSeries{
		Name: strings.TrimSpace(m[2]), Position: &pos, PositionEnd: nil, Total: nil,
	}
}

// chooseSeries picks the book's series: the candidate matching the title hint,
// else the proposal's own pick, else the hint alone.
func chooseSeries(p SourceProposal, hint *models.BookSeries) *models.BookSeries {
	if hint != nil {
		for _, alt := range p.SeriesAlts {
			if sameSeriesName(alt.Name, hint.Name) {
				return &models.BookSeries{
					Name: alt.Name, Position: alt.Position, PositionEnd: nil, Total: alt.Total,
				}
			}
		}
	}
	if s := p.series(); s != nil {
		return s
	}
	return hint
}

// sameSeriesName compares names ignoring case, a leading article and
// punctuation.
func sameSeriesName(a, b string) bool {
	na, nb := normalizeTitle(a), normalizeTitle(b)
	return na != "" && na == nb
}

// isPublisherCollection reports whether a series is an umbrella list or
// imprint, which never counts as started.
func isPublisherCollection(name string, total *int) bool {
	if publisherCollection.MatchString(name) {
		return true
	}
	return total != nil && *total > maxStorySeriesTotal
}

// coveredRange matches an explicit span of volumes, "books 1-5" or "volumes
// 1 to 3", in a title or description.
var coveredRange = regexp.MustCompile(
	`(?i)\b(?:books?|volumes?|vols?\.?|parts?)\s+(\d+)\s*(?:-|–|—|to|through)\s*(\d+)\b`)

// maxCoveredVolumes bounds a detected span so a stray "pages 1-300" style
// match can't mark a whole series as covered.
const maxCoveredVolumes = 20

// detectCoveredEnd returns the last volume an omnibus covers when its title or
// description names a span starting at the book's own position; nil otherwise,
// leaving anything unclear to the manual edit.
func detectCoveredEnd(series *models.BookSeries, texts ...string) *float64 {
	if series == nil || series.Position == nil {
		return nil
	}
	for _, text := range texts {
		for _, m := range coveredRange.FindAllStringSubmatch(text, -1) {
			from, errFrom := strconv.ParseFloat(m[1], 64)
			to, errTo := strconv.ParseFloat(m[2], 64)
			if errFrom != nil || errTo != nil || from != *series.Position ||
				to <= from || to-from >= maxCoveredVolumes {
				continue
			}
			return &to
		}
	}
	return nil
}

// contentsMarker starts the contents list of an omnibus description.
var contentsMarker = regexp.MustCompile(`(?i)\b(?:contains|includes|contents)\s*:`)

// minContentsTitle is the shortest normalized title matched in a contents
// list, so a short title can't match by accident.
const minContentsTitle = 5

// detectContentsEnd returns the last volume an omnibus covers when the
// contents list of its description names the series' volumes from the book's
// own position on, without a gap; nil otherwise.
func detectContentsEnd(
	series *models.BookSeries,
	description string,
	volumes []hardcover.SeriesBook,
) *float64 {
	loc := contentsMarker.FindStringIndex(description)
	if series == nil || series.Position == nil || loc == nil {
		return nil
	}
	contents := normalizeString(description[loc[1]:])

	var named []float64
	for _, v := range volumes {
		title := normalizeTitle(v.Book.Title)
		if v.Position >= *series.Position && len(title) >= minContentsTitle &&
			strings.Contains(contents, title) {
			named = append(named, v.Position)
		}
	}
	slices.Sort(named)
	if len(named) < 2 || named[0] != *series.Position {
		return nil
	}
	for i := 1; i < len(named); i++ {
		if named[i] != named[i-1]+1 {
			return nil
		}
	}
	return &named[len(named)-1]
}
