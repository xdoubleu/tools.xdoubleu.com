package books

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/apps/internal/domain/consumption"
	iapp "tools.xdoubleu.com/internal/app"
)

// librarySearchLimit bounds the library lookup that marks a match known.
const librarySearchLimit = 20

// FindBook looks a recommended book up in the external catalogs, for the
// taste app; nil when no provider has a book of that title. Known is set when
// userID's library already holds it, by ISBN or title.
func (app *Books) FindBook(
	ctx context.Context,
	userID, title, author string,
) (*consumption.CatalogMatch, error) {
	query := strings.TrimSpace(title + " " + author)
	proposals := app.services.Books.SearchExternal(ctx, query)
	titles := make([]string, len(proposals))
	for i, p := range proposals {
		titles[i] = p.Title
	}
	if i := consumption.BestTitle(titles, title); i >= 0 {
		p := proposals[i]
		known, err := app.inLibrary(ctx, userID, p.Title, p.ISBN13)
		if err != nil {
			return nil, err
		}
		ref := ""
		if p.ISBN13 != "" {
			ref = p.Source + ":" + p.ISBN13
		}
		return &consumption.CatalogMatch{
			Ref:   ref,
			Title: p.Title,
			Creator: strings.Join(
				p.Authors[:min(len(p.Authors), maxAuthors)],
				", ",
			),
			Year:         0,
			ImageURL:     p.CoverURL,
			URL:          "",
			Known:        known,
			OnMyServices: false,
			Audience:     readers(proposals, p),
		}, nil
	}
	return nil, nil //nolint:nilnil // no match is not an error
}

// readers is p's Hardcover reader count, else that of another proposal of
// the same title, as when p comes from a provider that counts none.
func readers(proposals []services.SourceProposal, p services.SourceProposal) *int {
	if p.Readers != nil {
		return p.Readers
	}
	for _, o := range proposals {
		if o.Readers != nil && consumption.SameTitle(o.Title, p.Title) {
			return o.Readers
		}
	}
	return nil
}

// WantBook adds the book a FindBook ref ("provider:isbn13") names to userID's
// to-read shelf, unless the library already holds it; for the taste app.
func (app *Books) WantBook(ctx context.Context, userID, ref string) error {
	provider, isbn, _ := strings.Cut(ref, ":")
	_, err := app.EnsureLibraryBook(ctx, userID, provider, isbn, domain.StatusToRead)
	if errors.Is(err, ErrExternalBookNotFound) {
		return &iapp.HTTPError{
			Status:  http.StatusNotFound,
			Message: "the book is no longer in its catalog",
		}
	}
	return err
}

// MarkBookSeen logs the book a FindBook ref names as read, with seen's rating,
// adding it to userID's library when absent; for the taste app.
func (app *Books) MarkBookSeen(
	ctx context.Context,
	userID, ref string,
	seen consumption.Seen,
) error {
	provider, isbn, _ := strings.Cut(ref, ":")
	bookID, err := app.EnsureLibraryBook(
		ctx,
		userID,
		provider,
		isbn,
		domain.StatusToRead,
	)
	if errors.Is(err, ErrExternalBookNotFound) {
		return &iapp.HTTPError{
			Status:  http.StatusNotFound,
			Message: "the book is no longer in its catalog",
		}
	}
	if err != nil {
		return err
	}
	return app.services.Library.SetStatus(ctx, userID, bookID, services.StatusUpdate{
		Status:    domain.StatusRead,
		Favourite: false,
		Rating:    strconv.Itoa(seen.Rating),
	})
}

// inLibrary reports whether userID's library holds isbn13 or a book named
// title.
func (app *Books) inLibrary(
	ctx context.Context,
	userID, title, isbn13 string,
) (bool, error) {
	if isbn13 != "" {
		has, err := app.services.Books.HasISBN13(ctx, userID, isbn13)
		if err != nil || has {
			return has, err
		}
	}
	books, _, err := app.services.Books.SearchLibrary(
		ctx, userID, title, librarySearchLimit, 0,
	)
	if err != nil {
		return false, err
	}
	for _, ub := range books {
		if ub.Book != nil && consumption.SameTitle(ub.Book.Title, title) {
			return true, nil
		}
	}
	return false, nil
}
