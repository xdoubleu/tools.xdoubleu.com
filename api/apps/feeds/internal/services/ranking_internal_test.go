package services

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/feeds/internal/models"
)

func rankItem(
	feed uuid.UUID,
	age time.Duration,
	now time.Time,
	cats ...string,
) models.Item {
	//nolint:exhaustruct // only the scored fields matter
	return models.Item{
		ID:          uuid.New(),
		FeedID:      feed,
		Categories:  cats,
		PublishedAt: now.Add(-age),
	}
}

func TestStrongCuratedKeepsOrderAboveThreshold(t *testing.T) {
	mk := func(score float64) models.CuratedItem {
		//nolint:exhaustruct // only the ranked fields matter
		return models.CuratedItem{
			CuratedCandidate: models.CuratedCandidate{
				Item: models.Item{ID: uuid.New()},
			},
			Score: score,
		}
	}
	a, b, weak, c := mk(0.9), mk(0.6), mk(0.3), mk(0.5)

	got := strongCurated([]models.CuratedItem{a, b, weak, c}, 2)

	assert.Equal(t, []uuid.UUID{a.Item.ID, b.Item.ID}, []uuid.UUID{got[0].ID, got[1].ID})
	assert.Len(t, got, 2)
	assert.Len(t, strongCurated([]models.CuratedItem{weak, c}, 5), 1)
}
