package services

import (
	"regexp"
	"strconv"
	"strings"

	"tools.xdoubleu.com/apps/books/internal/models"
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
		Name: strings.TrimSpace(m[2]), Position: &pos, Total: nil,
	}
}

// chooseSeries picks the book's series: the candidate matching the title hint,
// else the proposal's own pick, else the hint alone.
func chooseSeries(p SourceProposal, hint *models.BookSeries) *models.BookSeries {
	if hint != nil {
		for _, alt := range p.SeriesAlts {
			if sameSeriesName(alt.Name, hint.Name) {
				return &models.BookSeries{
					Name: alt.Name, Position: alt.Position, Total: alt.Total,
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
