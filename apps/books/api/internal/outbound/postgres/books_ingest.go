package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// UpsertBookBySourceURL inserts a catalog row keyed on the canonical source
// URL, refreshing metadata on conflict — the source_url mirror of
// UpsertBook's isbn13 path. book.SourceURL must be non-nil.
func (repo *BooksRepository) UpsertBookBySourceURL(
	ctx context.Context,
	book domain.Book,
) (*domain.Book, error) {
	pageCount, err := pgInt(book.PageCount)
	if err != nil {
		return nil, err
	}
	row, err := sqlc.New(repo.db).UpsertBookBySourceURL(
		ctx,
		sqlc.UpsertBookBySourceURLParams{
			Title:       book.Title,
			Authors:     book.Authors,
			CoverUrl:    book.CoverURL,
			Description: book.Description,
			PageCount:   pageCount,
			SourceUrl:   book.SourceURL,
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return bookFromModel(row), nil
}

// GetBookBySourceURL returns the catalog book with the given canonical source
// URL. Returns database.ErrResourceNotFound when no book matches.
func (repo *BooksRepository) GetBookBySourceURL(
	ctx context.Context,
	sourceURL string,
) (*domain.Book, error) {
	row, err := sqlc.New(repo.db).GetBookBySourceURL(ctx, &sourceURL)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return bookFromModel(row.BooksBook), nil
}

// SetBookContentHTML stores the readability-extracted article body for an
// in-app read, independent of any EPUB file that may or may not exist.
func (repo *BooksRepository) SetBookContentHTML(
	ctx context.Context,
	bookID uuid.UUID,
	html string,
) error {
	err := sqlc.New(repo.db).SetBookContentHTML(
		ctx,
		sqlc.SetBookContentHTMLParams{BookID: bookID, ContentHtml: &html},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// GetBookContentHTML returns the stored article HTML for a book in the
// caller's own library. Returns database.ErrResourceNotFound if the book
// isn't in the user's library; the returned pointer is nil if no content was
// ever stored for it.
func (repo *BooksRepository) GetBookContentHTML(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) (*string, error) {
	html, err := sqlc.New(repo.db).GetBookContentHTML(
		ctx,
		sqlc.GetBookContentHTMLParams{UserID: userID, BookID: bookID},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return html, nil
}
