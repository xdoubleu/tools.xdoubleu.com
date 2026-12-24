package services

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
)

// ErrItemNotFiltered is returned when restoring an item that is neither
// filtered nor expired.
var ErrItemNotFiltered = errors.New("item is not filtered or expired")

// restoreFetchTimeout keeps RestoreItem's content fetch under the server's
// write timeout (httpWriteTimeout in cmd/api/main.go), so the client always
// gets a response; a timed-out fetch restores without content.
const restoreFetchTimeout = 7 * time.Second

// RestoreItem returns one of the user's filtered or expired items to the
// inbox as unread at its original date; no rule filters it and it never
// expires again. An expired item is just unhidden. A filtered item without
// content gets its linked page fetched as ingest would; a failed fetch still
// restores it, without content.
func (s *FeedService) RestoreItem(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
) (*domain.Item, error) {
	item, err := s.items.GetByIDForUser(ctx, userID, itemID)
	if err != nil {
		return nil, err
	}
	if item.ExpiredAt != nil {
		return s.items.RestoreExpired(ctx, userID, itemID)
	}
	if item.FilteredAt == nil {
		return nil, ErrItemNotFiltered
	}

	content := ""
	if item.ContentHTML == "" {
		content = s.fetchRestoredContent(ctx, *item)
	}
	return s.items.Restore(ctx, userID, itemID, content)
}

// fetchRestoredContent fetches a filtered item's linked page, the fetch
// ingest skipped for it; email items have no page to fetch.
func (s *FeedService) fetchRestoredContent(
	ctx context.Context,
	item domain.Item,
) string {
	u, err := url.Parse(item.SourceURL)
	if err != nil || !isHTTPScheme(u.Scheme) {
		return ""
	}
	fetchCtx, cancel := context.WithTimeout(ctx, restoreFetchTimeout)
	defer cancel()
	title := item.Title
	return s.fetchLinkedPageHTML(fetchCtx, item.SourceURL, &title)
}
