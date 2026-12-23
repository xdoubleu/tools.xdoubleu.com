package learningpaths

import (
	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/services"
)

// The ports other apps are wired through. Apps never import each other, so
// cmd/api implements these.
type (
	// BookLookup finds and adds the books resources link to.
	BookLookup = services.BookLookup
	// FeedItemLookup finds the feed items resources link to.
	FeedItemLookup = services.FeedItemLookup
	// LinkedBook is a linked library book.
	LinkedBook = domain.LinkedBook
	// LinkedFeedItem is a linked feed item.
	LinkedFeedItem = domain.LinkedFeedItem
)

// ErrExternalBookNotFound is what BookLookup returns for an unknown book.
var ErrExternalBookNotFound = services.ErrExternalBookNotFound
