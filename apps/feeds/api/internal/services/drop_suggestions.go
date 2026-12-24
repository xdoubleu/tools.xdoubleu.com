package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
)

// A feed is suggested for dropping once it failed DropMinFailures polls in a
// row (hourly, so three days), or has at least DropMinItems items published
// within DropWindow of which at least DropMinDismissedPct percent are
// dismissed.
const (
	DropMinFailures     = 72
	DropMinItems        = 10
	DropMinDismissedPct = 90
	DropWindow          = 90 * 24 * time.Hour
)

// GetDropSuggestions returns the user's feeds worth unsubscribing from that
// they haven't dismissed. Nothing is removed until the user deletes a feed.
func (s *FeedService) GetDropSuggestions(
	ctx context.Context,
	userID string,
) ([]domain.DropSuggestion, error) {
	return s.feeds.ListDropSuggestions(ctx, userID, domain.DropCriteria{
		Since:           time.Now().Add(-DropWindow),
		MinFailures:     DropMinFailures,
		MinItems:        DropMinItems,
		MinDismissedPct: DropMinDismissedPct,
	})
}

// DismissDropSuggestion stops suggesting to drop feedID.
func (s *FeedService) DismissDropSuggestion(
	ctx context.Context,
	userID string,
	feedID uuid.UUID,
) error {
	return s.feeds.DismissDropSuggestion(ctx, userID, feedID)
}
