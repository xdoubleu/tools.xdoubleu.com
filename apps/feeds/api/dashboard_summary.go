package feeds

import (
	"context"

	"github.com/google/uuid"
)

// SharedItem is a feed item's summary and read state for learningpaths'
// linked resources; it omits the article body.
type SharedItem struct {
	Title      string
	SourceURL  string
	Read       bool
	Bookmarked bool
}

// GetItemByID returns an item scoped to userID, or
// database.ErrResourceNotFound when missing or owned by someone else.
func (a *Feeds) GetItemByID(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
) (*SharedItem, error) {
	item, err := a.Services.Feeds.GetItem(ctx, userID, itemID)
	if err != nil {
		return nil, err
	}

	return &SharedItem{
		Title:      item.Title,
		SourceURL:  item.SourceURL,
		Read:       item.ReadAt != nil,
		Bookmarked: item.Bookmarked,
	}, nil
}
