package http

import (
	"context"
	"strings"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
)

// NextVolume is the first volume that someone didn't read yet.
type NextVolume struct {
	Position *float64 `json:"position,omitempty"`
	Title    string   `json:"title"`
	Owned    bool     `json:"owned"`
}

// SeriesSummary is a series, and where someone is in it.
type SeriesSummary struct {
	Name string `json:"name"`

	State string `json:"state" enum:"wanted,in-progress,finished,dropped,not-a-series"`

	Total *int `json:"total,omitempty"`
	// Missing when every known volume is read.
	Next *NextVolume `json:"next,omitempty"`
	// The list of volumes could not be fetched, so this is only about the library.
	Incomplete bool `json:"incomplete"`
}

func (h *Handler) allSeries(
	ctx context.Context, _ *struct{},
) (*answers[SeriesSummary], error) {
	return many(ctx, h, func(s services.SeriesSummary) SeriesSummary {
		out := SeriesSummary{
			Name: s.Name, State: string(s.State), Total: s.Total, Next: nil,
			Incomplete: s.ExternalUnavailable,
		}
		if s.Next != nil {
			next := NextVolume(*s.Next)
			out.Next = &next
		}
		return out
	})(h.services.Books.ListSeries(ctx, visitor(ctx)))
}

// Volume is one volume of a series: someone's own book, or one they don't have.
type Volume struct {
	Position *float64      `json:"position,omitempty"`
	Book     *Book         `json:"book,omitempty"`
	External *ExternalBook `json:"external,omitempty"`
	// The omnibus of someone's own that has this volume in it.
	CoveredBy *Book `json:"coveredBy,omitempty"`
}

// WholeSeries is a series with its volumes, in order.
type WholeSeries struct {
	Name       string   `json:"name"`
	Total      *int     `json:"total,omitempty"`
	Volumes    []Volume `json:"volumes"         nullable:"false"`
	Incomplete bool     `json:"incomplete"`
	// Someone said this is only a publisher's line of books.
	NotASeries bool `json:"notASeries"`
}

func ownBook(ub *domain.UserBook) *Book {
	if ub == nil {
		return nil
	}
	book := bookFrom(*ub)
	return &book
}

func volumeFrom(e services.SeriesEntry) Volume {
	out := Volume{
		Position: e.Position, Book: ownBook(e.UserBook),
		External: nil, CoveredBy: ownBook(e.CoveredBy),
	}
	if e.External != nil {
		external := externalFrom(*e.External)
		out.External = &external
	}
	return out
}

func (h *Handler) series(ctx context.Context, in *Named) (*answer[WholeSeries], error) {
	return one(ctx, h, func(view *services.SeriesView) WholeSeries {
		return WholeSeries{
			Name: view.Name, Total: view.Total,
			Volumes:    listOf(view.Entries, volumeFrom),
			Incomplete: view.ExternalUnavailable, NotASeries: view.NotASeries,
		}
	})(h.services.Books.GetSeries(ctx, visitor(ctx), strings.TrimSpace(in.Name)))
}

// onSeries does something with a series of the visitor.
func (h *Handler) onSeries(
	ctx context.Context, in *Named,
	change func(ctx context.Context, userID, name string) error,
) (*struct{}, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return h.done(ctx, services.ErrSeriesNameRequired)
	}
	return h.done(ctx, change(ctx, visitor(ctx), name))
}

func (h *Handler) addSeries(ctx context.Context, in *Named) (*struct{}, error) {
	return h.onSeries(ctx, in, h.services.Books.AddSeries)
}

func (h *Handler) dropSeries(ctx context.Context, in *Named) (*struct{}, error) {
	return h.onSeries(ctx, in, h.services.Books.DropSeries)
}

func (h *Handler) undropSeries(ctx context.Context, in *Named) (*struct{}, error) {
	return h.onSeries(ctx, in, h.services.Books.UndoDropSeries)
}

func (h *Handler) notASeries(ctx context.Context, in *Named) (*struct{}, error) {
	return h.onSeries(ctx, in, h.marking(true))
}

func (h *Handler) aSeries(ctx context.Context, in *Named) (*struct{}, error) {
	return h.onSeries(ctx, in, h.marking(false))
}

func (h *Handler) marking(not bool) func(context.Context, string, string) error {
	return func(ctx context.Context, userID, name string) error {
		return h.services.Books.SetSeriesNotASeries(ctx, userID, name, not)
	}
}
