package protomap

import (
	"math"
	"strings"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	booksv1 "tools.xdoubleu.com/gen/books/v1"
)

func protoSeries(
	view *services.SeriesView,
	coverBaseURL string,
) *booksv1.GetSeriesResponse {
	entries := make([]*booksv1.SeriesEntry, len(view.Entries))
	for i, e := range view.Entries {
		entry := &booksv1.SeriesEntry{
			Position: e.Position,
		}
		if e.UserBook != nil {
			entry.UserBook = ProtoUserBook(*e.UserBook, coverBaseURL)
		}
		if e.External != nil {
			entry.External = ProtoExternalBook(*e.External)
		}
		if e.CoveredBy != nil {
			entry.CoveredBy = ProtoUserBook(*e.CoveredBy, coverBaseURL)
		}
		entries[i] = entry
	}
	return &booksv1.GetSeriesResponse{
		Name:                view.Name,
		Total:               Int32FromIntPtr(view.Total),
		Entries:             entries,
		ExternalUnavailable: view.ExternalUnavailable,
		NotASeries:          view.NotASeries,
	}
}

// SeriesFromProto trims the name (empty means no series) and drops a
// position that isn't a finite non-negative number.
func SeriesFromProto(name string, position *float64) *domain.BookSeries {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	if position != nil &&
		(*position < 0 || math.IsNaN(*position) || math.IsInf(*position, 0)) {
		position = nil
	}
	return &domain.BookSeries{
		Name:        name,
		Position:    position,
		PositionEnd: nil,
		Total:       nil,
	}
}

func protoSeriesState(state services.SeriesState) booksv1.SeriesState {
	switch state {
	case services.SeriesWanted:
		return booksv1.SeriesState_SERIES_STATE_WANTED
	case services.SeriesInProgress:
		return booksv1.SeriesState_SERIES_STATE_IN_PROGRESS
	case services.SeriesFinished:
		return booksv1.SeriesState_SERIES_STATE_FINISHED
	case services.SeriesDropped:
		return booksv1.SeriesState_SERIES_STATE_DROPPED
	case services.SeriesNotASeries:
		return booksv1.SeriesState_SERIES_STATE_NOT_A_SERIES
	}
	return booksv1.SeriesState_SERIES_STATE_UNSPECIFIED
}

// ListSeriesResponse maps the user's series with their derived states.
func ListSeriesResponse(series []services.SeriesSummary) *booksv1.ListSeriesResponse {
	out := make([]*booksv1.SeriesSummary, len(series))
	for i, s := range series {
		sum := &booksv1.SeriesSummary{
			Name:                s.Name,
			State:               protoSeriesState(s.State),
			Total:               Int32FromIntPtr(s.Total),
			ExternalUnavailable: s.ExternalUnavailable,
		}
		if s.Next != nil {
			sum.Next = &booksv1.NextSeriesVolume{
				Position: s.Next.Position,
				Title:    s.Next.Title,
				Owned:    s.Next.Owned,
			}
		}
		out[i] = sum
	}
	return &booksv1.ListSeriesResponse{Series: out}
}

// withPositionEnd sets the covered range's end on a series from the wire; an
// end that isn't a finite number past the position is dropped.
func withPositionEnd(series *domain.BookSeries, end *float64) *domain.BookSeries {
	if series == nil || series.Position == nil || end == nil ||
		math.IsNaN(*end) || math.IsInf(*end, 0) || *end <= *series.Position {
		return series
	}
	series.PositionEnd = end
	return series
}
