// Package wiring adapts one app to the ports of another. Apps never import each
// other, so the glue lives beside the server that runs them.
package wiring

import (
	"context"
	"errors"

	"github.com/google/uuid"

	books "tools.xdoubleu.com/apps/books/api"
	feeds "tools.xdoubleu.com/apps/feeds/api"
	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
)

// BookSource is what learning paths need from the books app.
type BookSource interface {
	GetLibraryBookByID(
		ctx context.Context, userID string, bookID uuid.UUID,
	) (*books.LibraryBook, error)
	EnsureLibraryBook(
		ctx context.Context, userID, provider, providerID, shelf string,
	) (uuid.UUID, error)
}

// FeedSource is what learning paths need from the feeds app.
type FeedSource interface {
	GetItemByID(
		ctx context.Context, userID string, itemID uuid.UUID,
	) (*feeds.SharedItem, error)
}

// LearningBooks gives learning paths the books app.
func LearningBooks(src BookSource) learningpaths.BookLookup {
	return learningBooks{src: src}
}

// LearningFeeds gives learning paths the feeds app.
func LearningFeeds(src FeedSource) learningpaths.FeedItemLookup {
	return learningFeeds{src: src}
}

// learningBooks adapts BookSource to the learningpaths.BookLookup port.
type learningBooks struct{ src BookSource }

func (p learningBooks) GetLibraryBook(
	ctx context.Context, userID string, bookID uuid.UUID,
) (*learningpaths.LinkedBook, error) {
	b, err := p.src.GetLibraryBookByID(ctx, userID, bookID)
	if err != nil {
		return nil, err
	}
	return &learningpaths.LinkedBook{
		Title:           b.Title,
		Status:          b.Status,
		ProgressPercent: b.ProgressPercent,
		CoverURL:        b.CoverURL,
	}, nil
}

func (p learningBooks) EnsureLibraryBook(
	ctx context.Context, userID, provider, providerID, shelf string,
) (uuid.UUID, error) {
	id, err := p.src.EnsureLibraryBook(ctx, userID, provider, providerID, shelf)
	if errors.Is(err, books.ErrExternalBookNotFound) {
		return uuid.Nil, learningpaths.ErrExternalBookNotFound
	}
	return id, err
}

// learningFeeds adapts FeedItemSource to the learningpaths.FeedItemLookup port.
type learningFeeds struct{ src FeedSource }

func (p learningFeeds) GetFeedItem(
	ctx context.Context, userID string, itemID uuid.UUID,
) (*learningpaths.LinkedFeedItem, error) {
	it, err := p.src.GetItemByID(ctx, userID, itemID)
	if err != nil {
		return nil, err
	}
	return &learningpaths.LinkedFeedItem{
		Title:      it.Title,
		SourceURL:  it.SourceURL,
		Read:       it.Read,
		Bookmarked: it.Bookmarked,
	}, nil
}
