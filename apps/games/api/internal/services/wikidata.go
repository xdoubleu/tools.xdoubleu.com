package services

import (
	"context"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
)

// WikidataStore reads the synced Wikidata series data.
type WikidataStore interface {
	Gaps(ctx context.Context, userID string) ([]domain.WikidataGap, error)
}

// WikidataService reports what Wikidata lacks for a user's library.
type WikidataService struct {
	store WikidataStore
}

// Gaps lists the user's games with no Wikidata item, no series, or a series
// without a position.
func (s *WikidataService) Gaps(
	ctx context.Context,
	userID string,
) ([]domain.WikidataGap, error) {
	return s.store.Gaps(ctx, userID)
}
