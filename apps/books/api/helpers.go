package books

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/services"
)

// ErrExternalBookNotFound is returned by EnsureLibraryBook for a provider
// reference no provider resolves.
var ErrExternalBookNotFound = services.ErrExternalNotFound

// LibraryBook is one library entry as other apps see it.
type LibraryBook struct {
	Title  string
	Status string
	// ProgressPercent is the pages-aware display percent.
	ProgressPercent int
	CoverURL        string
}

// GetLibraryBookByID returns one of userID's library entries, for
// learningpaths. ErrResourceNotFound also covers another user's book, so
// existence never leaks.
func (app *Books) GetLibraryBookByID(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) (*LibraryBook, error) {
	ub, err := app.services.Books.GetUserBook(ctx, userID, bookID)
	if err != nil {
		return nil, err
	}

	title := ""
	coverURL := ""
	if ub.Book != nil {
		title = ub.Book.Title
		if ub.Book.CoverURL != nil && *ub.Book.CoverURL != "" &&
			app.clients.PublicAPIBaseURL != "" {
			const enough = 4
			sum := sha256.Sum256([]byte(*ub.Book.CoverURL))
			coverURL = app.clients.PublicAPIBaseURL + "/books/api/cover/" +
				ub.Book.ID.String() + "?v=" + hex.EncodeToString(sum[:enough])
		}
	}
	return &LibraryBook{
		Title:           title,
		Status:          ub.Status,
		ProgressPercent: ub.DisplayProgressPercent(),
		CoverURL:        coverURL,
	}, nil
}

// EnsureLibraryBook resolves an external provider reference (as returned by
// SearchExternal) to a book in userID's library, adding it to shelf when
// absent; a book already owned keeps its shelf.
func (app *Books) EnsureLibraryBook(
	ctx context.Context,
	userID, provider, providerID, shelf string,
) (uuid.UUID, error) {
	ext, err := app.services.Books.GetExternal(ctx, provider, providerID)
	if err != nil {
		return uuid.Nil, err
	}
	ub, err := app.services.Books.AddToLibraryIfAbsent(ctx, userID, *ext, shelf)
	if err != nil {
		return uuid.Nil, err
	}
	return ub.BookID, nil
}
