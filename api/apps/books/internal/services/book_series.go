package services

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/internal/models"
	"tools.xdoubleu.com/apps/books/pkg/hardcover"
	"tools.xdoubleu.com/internal/platform/communication/httptools"
)

// seriesLookupTimeout leaves GetSeries time to degrade to the library when
// Hardcover is slow.
const seriesLookupTimeout = httptools.UpstreamTimeout

// SeriesEntry is one volume: the user's own book, or a Hardcover volume they
// don't have yet (External). An External volume an owned omnibus covers also
// has CoveredBy set and counts as owned.
type SeriesEntry struct {
	Position  *float64
	UserBook  *models.UserBook
	External  *SourceProposal
	CoveredBy *models.UserBook
}

// SeriesView is a series as the user sees it, in position order.
type SeriesView struct {
	Name    string
	Total   *int
	Entries []SeriesEntry
	// ExternalUnavailable means Hardcover couldn't be asked, so missing
	// volumes are unknown rather than absent.
	ExternalUnavailable bool
	// NotASeries means the user marked it a publisher line, not a reading
	// series; the volumes are still listed.
	NotASeries bool
}

// loneUnpositioned reports a series whose only known volume has no position:
// one book under an umbrella name (an adaptation group), not a reading series.
func (v *SeriesView) loneUnpositioned() bool {
	return len(v.Entries) == 1 && v.Entries[0].Position == nil
}

// GetSeries merges the user's books in the named series with Hardcover's
// volumes. A Hardcover volume matches a library book by title, else by
// position. A Hardcover failure degrades to the library alone.
func (s *BookService) GetSeries(
	ctx context.Context,
	userID string,
	name string,
) (*SeriesView, error) {
	owned, err := s.books.ListUserBooksInSeries(ctx, userID, name)
	if err != nil {
		return nil, err
	}

	entries, err := s.seriesStore.ListSeriesEntries(ctx, userID)
	if err != nil {
		return nil, err
	}
	view, total := s.buildSeriesView(ctx, name, owned, entries)
	if total != nil {
		if totalErr := s.books.SetSeriesTotals(
			ctx, map[string]int{name: *total},
		); totalErr != nil {
			s.logger.WarnContext(ctx, "failed to cache series total",
				"series", name, "error", totalErr)
		}
	}
	return view, nil
}

// buildSeriesView merges preloaded library books and entries with Hardcover. A
// non-nil total is Hardcover's count, for the caller to cache on the books.
func (s *BookService) buildSeriesView(
	ctx context.Context,
	name string,
	owned []models.UserBook,
	entries []models.SeriesEntry,
) (*SeriesView, *int) {
	view := &SeriesView{Name: name} //nolint:exhaustruct // filled below
	for i := range owned {
		if t := owned[i].Book.Series.Total; t != nil {
			view.Total = t
		}
	}

	hc, ok := s.fetchHardcoverSeries(ctx, name)
	view.ExternalUnavailable = !ok
	var cache *int
	if hc != nil && hc.Total != nil {
		view.Total = hc.Total
		cache = hc.Total
	}

	view.Entries = mergeSeriesEntries(name, owned, hc)
	for _, e := range entries {
		if e.Name == name {
			view.NotASeries = e.NotASeries
		}
	}
	return view, cache
}

// fetchHardcoverSeries reports ok=false when Hardcover is unconfigured or
// failed; a series Hardcover doesn't know is (nil, true).
func (s *BookService) fetchHardcoverSeries(
	ctx context.Context,
	name string,
) (*hardcover.Series, bool) {
	if s.hardcover == nil {
		return nil, false
	}
	if hc, hit := s.seriesCache.get(name); hit {
		return hc, true
	}

	ctx, cancel := context.WithTimeout(ctx, seriesLookupTimeout)
	defer cancel()
	hc, err := s.hardcover.GetSeries(ctx, name)
	if errors.Is(err, hardcover.ErrNotFound) {
		s.seriesCache.put(name, nil)
		return nil, true
	}
	if err != nil {
		s.logger.WarnContext(ctx, "hardcover series lookup failed",
			"series", name, "error", err)
		return nil, false
	}
	s.seriesCache.put(name, hc)
	return hc, true
}

func mergeSeriesEntries(
	name string,
	owned []models.UserBook,
	hc *hardcover.Series,
) []SeriesEntry {
	var volumes []hardcover.SeriesBook
	if hc != nil {
		volumes = mainVolumes(hc.Books)
	}
	owned = withDetectedRanges(owned, volumes)
	match := matchOwnedVolumes(owned, volumes)

	var entries []SeriesEntry
	used := make([]bool, len(owned))
	for v, vol := range volumes {
		pos := vol.Position
		if i := match[v]; i >= 0 {
			used[i] = true
			entries = append(entries, SeriesEntry{
				Position:  positionOr(owned[i].Book.Series.Position, &pos),
				UserBook:  &owned[i],
				External:  nil,
				CoveredBy: nil,
			})
			continue
		}
		covering := coveringBook(owned, vol.Position)
		ext := newSourceProposalFromCandidate("hardcover", hcCandidate(vol.Book))
		ext.SeriesName = name
		ext.SeriesPosition = &pos
		ext.SeriesTotal = hc.Total
		entries = append(entries, SeriesEntry{
			Position: &pos, UserBook: nil, External: &ext, CoveredBy: covering,
		})
	}

	for i := range owned {
		if !used[i] {
			entries = append(entries, SeriesEntry{
				Position:  owned[i].Book.Series.Position,
				UserBook:  &owned[i],
				External:  nil,
				CoveredBy: nil,
			})
		}
	}

	slices.SortStableFunc(entries, func(a, b SeriesEntry) int {
		if a.Position == nil || b.Position == nil {
			// Unpositioned entries sort last.
			return boolRank(a.Position == nil) - boolRank(b.Position == nil)
		}
		return cmp.Compare(*a.Position, *b.Position)
	})
	return entries
}

// mainVolumes keeps the whole-numbered volumes: Hardcover also files
// companions (0), translations and novellas (0.5, 4.5) under a series.
func mainVolumes(books []hardcover.SeriesBook) []hardcover.SeriesBook {
	out := make([]hardcover.SeriesBook, 0, len(books))
	for _, b := range books {
		if b.Position >= 1 && b.Position == math.Floor(b.Position) {
			out = append(out, b)
		}
	}
	return out
}

// withDetectedRanges fills the covered range of owned books without one from
// their description's contents list. It copies what it changes.
func withDetectedRanges(
	owned []models.UserBook,
	volumes []hardcover.SeriesBook,
) []models.UserBook {
	var out []models.UserBook
	for i := range owned {
		b := owned[i].Book
		if b == nil || b.Series == nil || b.Series.PositionEnd != nil ||
			b.Description == nil {
			continue
		}
		end := detectContentsEnd(b.Series, *b.Description, volumes)
		if end == nil {
			continue
		}
		if out == nil {
			out = slices.Clone(owned)
		}
		book, series := *b, *b.Series
		series.PositionEnd = end
		book.Series = &series
		out[i].Book = &book
	}
	if out == nil {
		return owned
	}
	return out
}

// matchOwnedVolumes maps each volume to the owned book it is (-1 for none):
// every title match first, then positions among what's left, so a mistyped
// position can't steal a volume another book matches by title.
func matchOwnedVolumes(owned []models.UserBook, volumes []hardcover.SeriesBook) []int {
	match := make([]int, len(volumes))
	used := make([]bool, len(owned))
	for v, vol := range volumes {
		match[v] = -1
		title := normalizeTitle(vol.Book.Title)
		if title == "" {
			continue
		}
		for i, ub := range owned {
			if !used[i] && normalizeTitle(ub.Book.Title) == title {
				match[v], used[i] = i, true
				break
			}
		}
	}
	for v, vol := range volumes {
		if match[v] >= 0 {
			continue
		}
		for i, ub := range owned {
			p := ub.Book.Series.Position
			if !used[i] && p != nil && *p == vol.Position {
				match[v], used[i] = i, true
				break
			}
		}
	}
	return match
}

// coveringBook is the owned omnibus whose range includes position pos, nil
// when none does. A book's own position doesn't count: that is a plain match.
func coveringBook(owned []models.UserBook, pos float64) *models.UserBook {
	for i := range owned {
		ser := owned[i].Book.Series
		if ser != nil && ser.PositionEnd != nil && ser.Covers(pos) {
			return &owned[i]
		}
	}
	return nil
}

func positionOr(p, fallback *float64) *float64 {
	if p != nil {
		return p
	}
	return fallback
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// mergeSeries is what a merge does with series: the winner's own, or the
// first loser's when the winner has none (inherited).
type mergeSeries struct {
	series    *models.BookSeries
	inherited bool
}

// seriesForMerge is best-effort: a failed lookup only loses the inheritance.
func (s *BookService) seriesForMerge(
	ctx context.Context,
	winnerID uuid.UUID,
	loserIDs []uuid.UUID,
) mergeSeries {
	books, err := s.books.GetBooksByIDs(ctx, append([]uuid.UUID{winnerID}, loserIDs...))
	if err != nil {
		s.logger.WarnContext(ctx, "failed to load series for merge",
			"bookID", winnerID, "error", err)
		return mergeSeries{} //nolint:exhaustruct // nothing to keep
	}
	byID := make(map[uuid.UUID]*models.BookSeries, len(books))
	for _, b := range books {
		byID[b.ID] = b.Series
	}
	if own := byID[winnerID]; own != nil {
		return mergeSeries{series: own, inherited: false}
	}
	for _, id := range loserIDs {
		if series := byID[id]; series != nil {
			return mergeSeries{series: series, inherited: true}
		}
	}
	return mergeSeries{} //nolint:exhaustruct // no entry has a series
}

// applyMergedMetadata writes a merge's resolved metadata, keeping the merged
// series unless the resolution names its own; without a resolution it only
// writes an inherited series, best-effort like seriesForMerge.
func (s *BookService) applyMergedMetadata(
	ctx context.Context,
	winnerID uuid.UUID,
	resolved *models.Book,
	ms mergeSeries,
) error {
	if resolved == nil {
		if !ms.inherited {
			return nil
		}
		if err := s.books.SetBookSeries(ctx, winnerID, ms.series); err != nil {
			s.logger.WarnContext(ctx, "failed to apply merged series",
				"bookID", winnerID, "error", err)
		}
		return nil
	}
	resolved.ID = winnerID
	if resolved.Series == nil {
		resolved.Series = ms.series
	}
	if err := s.books.UpdateBookByID(ctx, *resolved); err != nil {
		return fmt.Errorf("apply resolved metadata: %w", err)
	}
	return nil
}
