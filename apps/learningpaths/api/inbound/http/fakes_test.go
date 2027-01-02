//nolint:exhaustruct // sparse fixtures
package http_test

import (
	"context"
	"errors"

	"github.com/google/uuid"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	"tools.xdoubleu.com/common/api/kit/database"
)

//nolint:gochecknoglobals //needed for tests
var (
	book     = uuid.MustParse("11111111-1111-4111-8111-111111111111")
	feedItem = uuid.MustParse("22222222-2222-4222-8222-222222222222")
)

// elsewhere is what a test lets the app reach.
type elsewhere struct {
	books *library
	feeds *stream
}

func (e elsewhere) ports() learningpaths.Elsewhere {
	ports := learningpaths.Elsewhere{}
	if e.books != nil {
		ports.Books = e.books
	}
	if e.feeds != nil {
		ports.Feeds = e.feeds
	}
	return ports
}

type library struct{ err error }

func (l *library) GetLibraryBook(
	_ context.Context, _ string, id uuid.UUID,
) (*domain.LinkedBook, error) {
	if l.err != nil || id != book {
		return nil, errors.Join(l.err, database.ErrResourceNotFound)
	}
	return &domain.LinkedBook{
		Title: "The book", Status: "to_read", ProgressPercent: 40, CoverURL: "",
	}, nil
}

func (l *library) EnsureLibraryBook(
	context.Context, string, string, string, string,
) (uuid.UUID, error) {
	return book, l.err
}

func (l *library) SearchBooks(
	_ context.Context, _, query string,
) ([]domain.LinkChoice, error) {
	return []domain.LinkChoice{{ID: book, Title: query}}, l.err
}

type stream struct{}

func (*stream) GetFeedItem(
	_ context.Context, _ string, id uuid.UUID,
) (*domain.LinkedFeedItem, error) {
	if id != feedItem {
		return nil, database.ErrResourceNotFound
	}
	return &domain.LinkedFeedItem{
		Title: "The article", SourceURL: "", Read: true, Bookmarked: false,
	}, nil
}

func (*stream) SearchFeedItems(
	context.Context, string, string,
) ([]domain.LinkChoice, error) {
	return []domain.LinkChoice{{ID: feedItem, Title: "The article"}}, nil
}
