package learningpaths

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/services"
	booksclient "tools.xdoubleu.com/common/api/clients/books"
	feedsclient "tools.xdoubleu.com/common/api/clients/feeds"
	"tools.xdoubleu.com/common/api/kit/database"
)

// HTTPBooks adapts the Books app's own HTTP API to the ports Learning paths uses.
func HTTPBooks(c *booksclient.Client) Books {
	return httpBooks{client: c}
}

type httpBooks struct{ client *booksclient.Client }

func bookError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, booksclient.ErrNotFound):
		return database.ErrResourceNotFound
	case errors.Is(err, booksclient.ErrExternalNotFound):
		return ErrExternalBookNotFound
	default:
		return errors.Join(services.ErrAppUnavailable, err)
	}
}

func (b httpBooks) GetLibraryBook(
	ctx context.Context, userID string, bookID uuid.UUID,
) (*LinkedBook, error) {
	book, err := b.client.GetLibraryBook(ctx, userID, bookID)
	if err != nil {
		return nil, bookError(err)
	}
	return &LinkedBook{
		Title: book.Title, Status: book.Status,
		ProgressPercent: book.ProgressPercent, CoverURL: book.CoverURL,
	}, nil
}

func (b httpBooks) EnsureLibraryBook(
	ctx context.Context, userID, provider, providerID, shelf string,
) (uuid.UUID, error) {
	id, err := b.client.EnsureLibraryBook(ctx, userID, provider, providerID, shelf)
	if err != nil {
		return uuid.Nil, bookError(err)
	}
	return id, nil
}

func (b httpBooks) SearchBooks(
	ctx context.Context, userID, query string,
) ([]domain.LinkChoice, error) {
	found, err := b.client.SearchLibrary(ctx, userID, query)
	if err != nil {
		return nil, bookError(err)
	}
	out := make([]domain.LinkChoice, 0, len(found))
	for _, c := range found {
		out = append(out, domain.LinkChoice{ID: c.ID, Title: c.Title})
	}
	return out, nil
}

// HTTPFeeds adapts the Feeds app's own HTTP API to the ports Learning paths uses.
func HTTPFeeds(c *feedsclient.Client) Feeds {
	return httpFeeds{client: c}
}

type httpFeeds struct{ client *feedsclient.Client }

func feedError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, feedsclient.ErrNotFound) {
		return database.ErrResourceNotFound
	}
	return errors.Join(services.ErrAppUnavailable, err)
}

func (f httpFeeds) GetFeedItem(
	ctx context.Context, userID string, itemID uuid.UUID,
) (*LinkedFeedItem, error) {
	item, err := f.client.GetItem(ctx, userID, itemID)
	if err != nil {
		return nil, feedError(err)
	}
	return &LinkedFeedItem{
		Title: item.Title, SourceURL: item.SourceURL,
		Read: item.Read, Bookmarked: item.Bookmarked,
	}, nil
}

func (f httpFeeds) SearchFeedItems(
	ctx context.Context, userID, query string,
) ([]domain.LinkChoice, error) {
	found, err := f.client.SearchItems(ctx, userID, query)
	if err != nil {
		return nil, feedError(err)
	}
	out := make([]domain.LinkChoice, 0, len(found))
	for _, c := range found {
		out = append(out, domain.LinkChoice{ID: c.ID, Title: c.Title})
	}
	return out, nil
}
