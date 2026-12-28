package http

import (
	"context"
	"strings"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
)

// Shelf is a shelf that someone made, or the one of dropped books.
type Shelf struct {
	Name  string `json:"name"`
	Books []Book `json:"books" nullable:"false"`
}

// Library is everything someone has, by shelf.
type Library struct {
	Reading  []Book  `json:"reading"  nullable:"false"`
	Wishlist []Book  `json:"wishlist" nullable:"false"`
	Finished []Book  `json:"finished" nullable:"false"`
	Shelves  []Shelf `json:"shelves"  nullable:"false"`
}

func libraryFrom(view services.LibraryView) Library {
	return Library{
		Reading:  listOf(view.Reading, bookFrom),
		Wishlist: listOf(view.Wishlist, bookFrom),
		Finished: listOf(view.Finished, bookFrom),
		Shelves: listOf(view.Shelves, func(s services.Shelf) Shelf {
			return Shelf{Name: s.Name, Books: listOf(s.Books, bookFrom)}
		}),
	}
}

func (h *Handler) library(ctx context.Context, _ *struct{}) (*answer[Library], error) {
	return one(ctx, h, libraryFrom)(h.services.Books.LibraryView(ctx, visitor(ctx)))
}

type newBook struct {
	Body struct {
		// The site it was found on, or manual.
		Provider    string `json:"provider"              maxLength:"50"`
		Title       string `json:"title"                 maxLength:"1000"  minLength:"1"`
		Author      string `json:"author,omitempty"      maxLength:"1000"`
		ISBN13      string `json:"isbn13,omitempty"      maxLength:"20"`
		CoverURL    string `json:"coverUrl,omitempty"    maxLength:"2000"`
		Description string `json:"description,omitempty" maxLength:"50000"`
		// A shelf; to-read without one.
		Status string  `json:"status,omitempty" maxLength:"200"`
		Series *Series `json:"series,omitempty"`
	}
}

func (h *Handler) add(ctx context.Context, in *newBook) (*struct{}, error) {
	status := in.Body.Status
	if status == "" {
		status = domain.StatusToRead
	}
	book := services.SourceProposal{ //nolint:exhaustruct // the rest is of a scan
		Source:      in.Body.Provider,
		Title:       in.Body.Title,
		Authors:     []string{in.Body.Author},
		ISBN13:      in.Body.ISBN13,
		CoverURL:    in.Body.CoverURL,
		Description: in.Body.Description,
	}
	if series := seriesOf(in.Body.Series); series != nil {
		book.SeriesName, book.SeriesPosition = series.Name, series.Position
		if deref(series.Total) > 0 {
			book.SeriesTotal = series.Total
		}
	}
	_, err := h.services.Books.AddToLibrary(
		ctx, visitor(ctx), book, status, []string{},
	)
	return h.done(ctx, err)
}

// Found is one page of what a search in the library found.
type Found struct {
	Books []Book `json:"books" nullable:"false"`
	More  bool   `json:"more"`
}

type search struct {
	Query string `query:"q"    maxLength:"200"`
	Page  int32  `query:"page"                 default:"1" maximum:"10000" minimum:"1"`
}

const searchPageSize = 20

func (h *Handler) search(ctx context.Context, in *search) (*answer[Found], error) {
	query := strings.TrimSpace(in.Query)
	if query == "" {
		return &answer[Found]{Body: Found{Books: []Book{}, More: false}}, nil
	}
	books, more, err := h.services.Books.SearchLibrary(
		ctx, visitor(ctx), query, searchPageSize, (in.Page-1)*searchPageSize,
	)
	return one(ctx, h, func(books []domain.UserBook) Found {
		return Found{Books: listOf(books, bookFrom), More: more}
	})(books, err)
}

type searchElsewhere struct {
	Query string `query:"q" maxLength:"200"`
}

func (h *Handler) searchExternal(
	ctx context.Context, in *searchElsewhere,
) (*answers[ExternalBook], error) {
	query := strings.TrimSpace(in.Query)
	if query == "" {
		return &answers[ExternalBook]{Body: []ExternalBook{}}, nil
	}
	return many(ctx, h, externalFrom)(services.FilterExternalByQuery(
		query, h.services.Books.SearchExternal(ctx, query),
	), nil)
}

type externalPath struct {
	Provider string `path:"provider"`
	// The ISBN: both sites are asked by that.
	ID string `path:"id"`
}

func (h *Handler) external(
	ctx context.Context, in *externalPath,
) (*answer[ExternalBook], error) {
	return one(ctx, h, func(p *services.SourceProposal) ExternalBook {
		return externalFrom(*p)
	})(h.services.Books.GetExternal(ctx, in.Provider, in.ID))
}

// Finishes counts the finished books up to each day.
type Finishes struct {
	From string `json:"from" format:"date"`
	To   string `json:"to"   format:"date"`
	Days []Day  `json:"days"               nullable:"false"`
}

// Day is a day, and how many books were finished by then.
type Day struct {
	Day   string `json:"day"   format:"date"`
	Total string `json:"total"`
}

type period struct {
	// Without these it is the last year.
	From string `query:"from" format:"date"`
	To   string `query:"to"   format:"date"`
}

func (h *Handler) finishes(
	ctx context.Context, in *period,
) (*answer[Finishes], error) {
	from, to := services.ParseProgressRange(in.From, in.To)
	days, totals, err := h.services.Progress.GetByDates(ctx, visitor(ctx), from, to)
	return one(ctx, h, func(days []string) Finishes {
		out := Finishes{
			From: from.Format(domain.ProgressDateFormat),
			To:   to.Format(domain.ProgressDateFormat),
			Days: make([]Day, 0, len(days)),
		}
		for i, day := range days {
			out.Days = append(out.Days, Day{Day: day, Total: totals[i]})
		}
		return out
	})(days, err)
}

type importedFile struct {
	Body struct {
		// What Goodreads exports.
		CSV string `json:"csv" minLength:"1"`
	}
}

// Imported counts the books of an import.
type Imported struct {
	Books int `json:"books"`
}

// importCSV goes on when the visitor leaves, so that no import stops halfway.
func (h *Handler) importCSV(
	ctx context.Context, in *importedFile,
) (*answer[Imported], error) {
	return one(ctx, h, func(books int) Imported { return Imported{Books: books} })(
		h.services.Catalog.ImportBooks(
			context.WithoutCancel(ctx), visitor(ctx), strings.NewReader(in.Body.CSV),
		))
}
