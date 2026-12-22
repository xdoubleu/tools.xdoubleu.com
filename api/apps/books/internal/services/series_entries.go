package services

import (
	"context"

	"tools.xdoubleu.com/apps/books/internal/models"
)

// SeriesState is where a series stands for a user. NotASeries wins over
// dropped, which wins over the rest.
type SeriesState string

const (
	SeriesWanted     SeriesState = "wanted"
	SeriesInProgress SeriesState = "in-progress"
	SeriesFinished   SeriesState = "finished"
	SeriesDropped    SeriesState = "dropped"
	// SeriesNotASeries is a publisher line the user doesn't read as a series.
	SeriesNotASeries SeriesState = "not-a-series"
)

// NextVolume is the lowest-positioned volume not read yet.
type NextVolume struct {
	Position *float64
	Title    string
	Owned    bool
}

// SeriesSummary is a series with its derived state.
type SeriesSummary struct {
	Name  string
	State SeriesState
	Total *int
	// Next is nil when every known volume is read.
	Next *NextVolume
	// ExternalUnavailable means Hardcover couldn't be asked, so the state
	// covers the library's volumes only.
	ExternalUnavailable bool
}

// AddSeries puts a series on the user's backlog; book statuses are untouched.
func (s *BookService) AddSeries(ctx context.Context, userID string, name string) error {
	return s.seriesStore.AddSeriesEntry(ctx, userID, name)
}

// DropSeries drops a series, creating its entry when there is none.
func (s *BookService) DropSeries(
	ctx context.Context,
	userID string,
	name string,
) error {
	return s.seriesStore.DropSeries(ctx, userID, name)
}

// UndoDropSeries restores a dropped series, or returns ErrResourceNotFound
// when the user has no entry for it.
func (s *BookService) UndoDropSeries(
	ctx context.Context,
	userID string,
	name string,
) error {
	return s.seriesStore.UndoDropSeries(ctx, userID, name)
}

// SetSeriesNotASeries marks a series as not a reading series, or restores it
// (ErrResourceNotFound when clearing a series with no entry).
func (s *BookService) SetSeriesNotASeries(
	ctx context.Context,
	userID string,
	name string,
	notASeries bool,
) error {
	return s.seriesStore.SetSeriesNotASeries(ctx, userID, name, notASeries)
}

// ListSeries lists the user's series by name: those with an entry plus those
// they have started (publisher collections excepted), each with its derived state.
func (s *BookService) ListSeries(
	ctx context.Context,
	userID string,
) ([]SeriesSummary, error) {
	entries, err := s.seriesStore.ListSeriesEntries(ctx, userID)
	if err != nil {
		return nil, err
	}
	started, err := s.seriesStore.ListStartedSeriesNames(ctx, userID)
	if err != nil {
		return nil, err
	}

	dropped := make(map[string]bool, len(entries))
	notASeries := make(map[string]bool, len(entries))
	names := make([]string, 0, len(entries)+len(started))
	for _, e := range entries {
		dropped[e.Name] = e.Dropped
		notASeries[e.Name] = e.NotASeries
		names = append(names, e.Name)
	}
	listed := len(names)
	for _, name := range started {
		if _, ok := dropped[name]; !ok && !isPublisherCollection(name, nil) {
			names = append(names, name)
		}
	}

	owned, err := s.stores.series.ListUserBooksInSeriesNames(
		ctx, userID, withoutNames(names, notASeries),
	)
	if err != nil {
		return nil, err
	}

	totals := map[string]int{}
	out := make([]SeriesSummary, 0, len(names))
	for i, name := range names {
		if notASeries[name] {
			// Stateless: no volumes or Hardcover lookup, just the marker.
			out = append(out, SeriesSummary{
				Name: name, State: SeriesNotASeries, Total: nil, Next: nil,
				ExternalUnavailable: false,
			})
			continue
		}
		view, total := s.buildSeriesView(ctx, name, owned[name], entries)
		if total != nil {
			totals[name] = *total
		}
		// An explicit want lists a collection; merely owning a volume does not.
		if i >= listed && isPublisherCollection(view.Name, view.Total) {
			continue
		}
		if view.loneUnpositioned() {
			continue
		}
		out = append(out, summarizeSeries(view, dropped[name]))
	}
	if err = s.stores.series.SetSeriesTotals(ctx, totals); err != nil {
		s.logger.WarnContext(ctx, "failed to cache series totals", "error", err)
	}
	return out, nil
}

// withoutNames returns names minus those set in skip.
func withoutNames(names []string, skip map[string]bool) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		if !skip[name] {
			out = append(out, name)
		}
	}
	return out
}

func summarizeSeries(view *SeriesView, dropped bool) SeriesSummary {
	sum := SeriesSummary{
		Name:                view.Name,
		State:               SeriesWanted,
		Total:               view.Total,
		Next:                nil,
		ExternalUnavailable: view.ExternalUnavailable,
	}

	started := false
	for _, e := range view.Entries {
		status := ""
		switch {
		case e.UserBook != nil:
			status = e.UserBook.Status
		case e.CoveredBy != nil:
			status = e.CoveredBy.Status
		}
		if status == models.StatusRead {
			started = true
			continue
		}
		if status == models.StatusReading {
			started = true
		}
		if sum.Next == nil {
			sum.Next = nextVolume(e)
		}
	}

	switch {
	case dropped:
		sum.State = SeriesDropped
	case started && sum.Next == nil:
		sum.State = SeriesFinished
	case started:
		sum.State = SeriesInProgress
	}
	return sum
}

func nextVolume(e SeriesEntry) *NextVolume {
	owned := e.UserBook != nil || e.CoveredBy != nil
	next := &NextVolume{Position: e.Position, Title: "", Owned: owned}
	switch {
	case e.UserBook != nil && e.UserBook.Book != nil:
		next.Title = e.UserBook.Book.Title
	case e.External != nil:
		next.Title = e.External.Title
	}
	return next
}
