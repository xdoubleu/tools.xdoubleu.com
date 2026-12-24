package services

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
)

func candidate(
	feed uuid.UUID,
	age time.Duration,
	now time.Time,
	cats ...string,
) domain.CuratedCandidate {
	//nolint:exhaustruct // only the ranked fields matter
	return domain.CuratedCandidate{
		Item:      rankItem(feed, age, now, cats...),
		FeedTitle: "Blog",
	}
}

func TestRankCuratedPrefersOpenedAndExplainsIt(t *testing.T) {
	now := time.Now()
	loved, skipped := uuid.New(), uuid.New()
	feeds := map[uuid.UUID]domain.SignalStat{
		loved:   {Opened: 6, Read: 2, Dismissed: 0},
		skipped: {Opened: 0, Read: 0, Dismissed: 8},
	}
	cands := []domain.CuratedCandidate{
		candidate(skipped, time.Hour, now),
		candidate(loved, time.Hour, now),
	}
	got := rankCurated(cands, feeds, nil, now)
	require.Len(t, got, 2)
	assert.Equal(t, loved, got[0].Item.FeedID)
	assert.Equal(t, "You often open items from Blog", got[0].Why)
	assert.Contains(t, got[1].Why, "skip")
	assert.Greater(t, got[0].Score, got[1].Score)
}

func TestRankCuratedTopicReason(t *testing.T) {
	now := time.Now()
	feed := uuid.New()
	topics := map[string]domain.SignalStat{"go": {Opened: 5, Read: 0, Dismissed: 0}}
	cands := []domain.CuratedCandidate{
		candidate(feed, time.Hour, now, "Go"),
		candidate(feed, 2*time.Hour, now),
	}
	got := rankCurated(cands, nil, topics, now)
	require.Len(t, got, 2)
	assert.Equal(t, "You often open Go items", got[0].Why)
}

func TestRankCuratedNoHistoryIsNeutralAndDecays(t *testing.T) {
	now := time.Now()
	feed := uuid.New()
	got := rankCurated([]domain.CuratedCandidate{
		candidate(feed, 5*day, now),
		candidate(feed, time.Hour, now),
	}, nil, nil, now)
	assert.Equal(t, "New from Blog", got[0].Why)
	assert.Less(t, got[1].Score, got[0].Score)
}

func TestHistoryScoreLowForDismissedFeedAndTopic(t *testing.T) {
	now := time.Now()
	feed := uuid.New()
	feeds := map[uuid.UUID]domain.SignalStat{feed: {Opened: 0, Read: 0, Dismissed: 10}}
	topics := map[string]domain.SignalStat{"ads": {Opened: 0, Read: 0, Dismissed: 10}}
	h := historyScore(rankItem(feed, 0, now, "Ads"), feeds, topics)
	assert.Less(t, h.base, lowScoreBase)
	h = historyScore(rankItem(uuid.New(), 0, now), feeds, topics)
	assert.InDelta(t, priorRate, h.base, 0.001)
}

func TestRankCuratedBoostsLastChance(t *testing.T) {
	now := time.Now()
	feed := uuid.New()
	plain := candidate(feed, time.Hour, now)
	fading := candidate(feed, time.Hour, now)
	soon := now.Add(time.Hour)
	fading.Item.ExpiresAt = &soon

	got := rankCurated([]domain.CuratedCandidate{plain, fading}, nil, nil, now)

	assert.Equal(t, fading.Item.ID, got[0].Item.ID)
	assert.InDelta(t, lastChanceBoost, got[0].Score-got[1].Score, 1e-9)
}
