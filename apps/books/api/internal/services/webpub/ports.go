package webpub

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

// BookFileStore is the stored-file lookup the webpub service reads.
type BookFileStore interface {
	GetByBookAndFormat(
		ctx context.Context,
		userID string,
		bookID uuid.UUID,
		format string,
	) (*domain.BookFile, error)
}
