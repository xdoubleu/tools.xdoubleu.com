package http

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/apps/books/api/internal/services/positions"
)

// Position is a place in a book: a page of a PDF, or a part of an EPUB with how
// many characters into it.
type Position struct {
	Href   string `json:"href,omitempty"   maxLength:"2000"`
	Offset int    `json:"offset,omitempty"                  minimum:"0"`
	Page   int    `json:"page,omitempty"                    minimum:"0"`
}

func positionFrom(p domain.ReadingPosition) Position {
	return Position{Href: p.Href, Offset: p.Offset, Page: p.Page}
}

// Reading is how far someone is, on whichever device was last.
type Reading struct {
	Source   string    `json:"source"`
	Percent  int       `json:"percent"`
	Location string    `json:"location,omitempty"`
	Position *Position `json:"position,omitempty"`
	// The same place in the printed copy, and how that page starts.
	PhysicalPage    int        `json:"physicalPage,omitempty"`
	PhysicalExcerpt string     `json:"physicalExcerpt,omitempty"`
	ReadAt          *time.Time `json:"readAt,omitempty"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

// Read holds how far someone is, if they started.
type Read struct {
	Reading *Reading `json:"reading,omitempty"`
}

func readFrom(view *services.ReadingStateView) Read {
	if view == nil {
		return Read{Reading: nil}
	}
	out := Reading{
		Source:          view.State.Source,
		Percent:         view.State.Percent,
		Location:        deref(view.State.Location),
		Position:        nil,
		PhysicalPage:    view.PhysicalPage,
		PhysicalExcerpt: view.PhysicalExcerpt,
		ReadAt:          view.State.ReadAt,
		UpdatedAt:       view.State.UpdatedAt,
	}
	if view.HasPosition {
		position := positionFrom(view.Position)
		out.Position = &position
	}
	return Read{Reading: &out}
}

func (h *Handler) reading(ctx context.Context, in *Path) (*answer[Read], error) {
	return one(ctx, h, readFrom)(
		h.services.Library.ReadingState(ctx, visitor(ctx), idOf(in.ID)))
}

type newReading struct {
	Path
	Body struct {
		Source string `json:"source" enum:"web,kobo,manual,physical"`

		Percent  int    `json:"percent"            maximum:"100"    minimum:"0"`
		Location string `json:"location,omitempty" maxLength:"2000"`

		Position *Position  `json:"position,omitempty"`
		ReadAt   *time.Time `json:"readAt,omitempty"`
	}
}

// positionOf accepts none, a page, or a part of an EPUB: never two at once.
func positionOf(p *Position) (*domain.ReadingPosition, bool) {
	if p == nil {
		return nil, true
	}
	page := p.Page > 0 && p.Href == "" && p.Offset == 0
	part := p.Page == 0 && p.Href != ""
	return &domain.ReadingPosition{Href: p.Href, Offset: p.Offset, Page: p.Page},
		page || part
}

func (h *Handler) setReading(ctx context.Context, in *newReading) (*struct{}, error) {
	position, valid := positionOf(in.Body.Position)
	if !valid {
		return nil, huma.NewError(http.StatusUnprocessableEntity,
			"a position is a page, or an href with an offset")
	}
	var location *string
	if in.Body.Location != "" {
		location = &in.Body.Location
	}
	return h.done(ctx, h.services.Books.UpdateReadingProgress(ctx,
		domain.BookReadingState{
			UserID:       visitor(ctx),
			BookID:       idOf(in.ID),
			Source:       in.Body.Source,
			Percent:      in.Body.Percent,
			Location:     location,
			KoboLocation: nil,
			Position:     position,
			ReadAt:       in.Body.ReadAt,
			UpdatedAt:    time.Time{},
		},
	))
}

// Anchor says where in the EPUB a page of the printed copy starts.
type Anchor struct {
	Page   int    `json:"page"             minimum:"1"`
	Href   string `json:"href"                         maxLength:"2000"`
	Offset int    `json:"offset,omitempty" minimum:"0"`
}

// PrintedCopy is what someone told about their printed copy.
type PrintedCopy struct {
	PageCount int `json:"pageCount,omitempty" maximum:"100000" minimum:"0"`
	// The page on which the text starts, after the title pages.
	TextStartPage int `json:"textStartPage,omitempty" maximum:"100000" minimum:"0"`

	Anchors []Anchor `json:"anchors" maxItems:"50" nullable:"false"`
}

// Chapter is a chapter of the EPUB, to match with a page.
type Chapter struct {
	Title    string   `json:"title"`
	Position Position `json:"position"`
}

// Copy is the printed copy, and what there is to match it with.
type Copy struct {
	PrintedCopy
	// Whether pages of the copy can be turned into places in the file.
	Syncable bool `json:"syncable"`
	// Whether the file knows the page numbers of a printed edition.
	HasPrintPages bool      `json:"hasPrintPages"`
	Chapters      []Chapter `json:"chapters"      nullable:"false"`
}

func copyFrom(view *positions.PhysicalCopyView) Copy {
	return Copy{
		PrintedCopy: PrintedCopy{
			PageCount:     view.Copy.PageCount,
			TextStartPage: view.Copy.TextStartPage,
			Anchors: listOf(view.Copy.Anchors, func(a domain.PhysicalAnchor) Anchor {
				return Anchor{Page: a.Page, Href: a.Href, Offset: a.Offset}
			}),
		},
		Syncable:      view.Syncable,
		HasPrintPages: view.HasPrintPages,
		Chapters: listOf(view.Chapters, func(c positions.PhysicalChapter) Chapter {
			return Chapter{Title: c.Title, Position: positionFrom(c.Position)}
		}),
	}
}

func (h *Handler) copy(ctx context.Context, in *Path) (*answer[Copy], error) {
	return one(ctx, h, copyFrom)(
		h.services.Physical.Copy(ctx, visitor(ctx), idOf(in.ID)))
}

type newCopy struct {
	Path
	Body PrintedCopy
}

func (h *Handler) setCopy(ctx context.Context, in *newCopy) (*struct{}, error) {
	return h.done(ctx, h.services.Physical.UpdateCopy(
		ctx, visitor(ctx), idOf(in.ID), domain.PhysicalCopy{
			PageCount:     in.Body.PageCount,
			TextStartPage: in.Body.TextStartPage,
			Anchors: listOf(in.Body.Anchors, func(a Anchor) domain.PhysicalAnchor {
				return domain.PhysicalAnchor{
					Page:   a.Page,
					Href:   a.Href,
					Offset: a.Offset,
				}
			}),
			Syncable: false,
		},
	))
}
