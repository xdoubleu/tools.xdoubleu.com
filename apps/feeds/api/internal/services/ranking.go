package services

import (
	"context"
	"time"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
)

const (
	// TopItemsCount is the length of the ranked "Today's top" list.
	TopItemsCount = 10
	// StrongItemsCount caps the dashboard's strong items.
	StrongItemsCount = 5
	// StrongScore is the curated score an unread item needs to count as
	// strong; an item with no history scores priorRate.
	StrongScore = 0.5

	day            = 24 * time.Hour
	rankingHistory = 90 * day
	// Laplace prior: a feed or category with no history reads as priorRate.
	priorRate   = 0.3
	priorWeight = 2.0
	// halfLife halves an item's score every 48h of age.
	halfLife = 2 * day
	half     = 0.5
	// lastChanceBoost lifts items about to expire, undecayed.
	lastChanceBoost = 0.15
)

// smoothedRate is part/total pulled towards priorRate for small samples.
func smoothedRate(part, total int) float64 {
	return (float64(part) + priorRate*priorWeight) / (float64(total) + priorWeight)
}

// ListStrongItems returns the user's unread items from the curated ranking
// scoring at least StrongScore, in curated order, at most StrongItemsCount.
func (s *FeedService) ListStrongItems(
	ctx context.Context,
	userID string,
) ([]domain.Item, error) {
	ranked, err := s.ListCuratedFeed(ctx, userID, CuratedMaxCount)
	if err != nil {
		return nil, err
	}
	return strongCurated(ranked, StrongItemsCount), nil
}

// strongCurated keeps the first n ranked items scoring at least StrongScore.
func strongCurated(ranked []domain.CuratedItem, n int) []domain.Item {
	out := make([]domain.Item, 0, n)
	for _, c := range ranked {
		if len(out) == n {
			break
		}
		if c.Score >= StrongScore {
			out = append(out, c.Item)
		}
	}
	return out
}
