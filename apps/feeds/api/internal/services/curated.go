package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
)

const (
	// CuratedMaxCount caps a curated feed page.
	CuratedMaxCount = 100

	curatedCandidates = 1000
	// A feed or topic needs minSignals signals before the reason names it.
	minSignals   = 3
	likedRate    = 0.6
	dislikedRate = 0.2
	// lowScoreBase is the history score under which an old unread item
	// quietly expires; lowScoreAge is how old it must be.
	lowScoreBase = 0.15
	lowScoreAge  = 3 * day
	expiryBatch  = 500
)

// ErrInvalidSignalKind is returned for a signal kind other than opened, read
// or dismissed.
var ErrInvalidSignalKind = errors.New("signal kind must be opened, read or dismissed")

// signalRate is the smoothed share of positive signals; opened and read are
// positive, dismissed negative.
func signalRate(st domain.SignalStat) (float64, int) {
	pos := st.Opened + st.Read
	total := pos + st.Dismissed
	return smoothedRate(pos, total), total
}

// history is an item's undecayed score and the feed and topic rates behind
// it, with how many signals each rests on.
type history struct {
	base, feedRate, topicRate float64
	feedN, topicN             int
}

// historyScore scores an item from its feed's and topic's signals.
func historyScore(
	item domain.Item,
	feeds map[uuid.UUID]domain.SignalStat,
	topics map[string]domain.SignalStat,
) history {
	var h history
	h.feedRate, h.feedN = signalRate(feeds[item.FeedID])
	h.topicRate = h.feedRate
	if len(item.Categories) > 0 {
		rate, n := signalRate(topics[strings.ToLower(item.Categories[0])])
		if n > 0 {
			h.topicRate, h.topicN = rate, n
		}
	}
	h.base = (h.feedRate + h.topicRate) / 2 //nolint:mnd // equal weights
	return h
}

// whyRanked is a short reason for the item's rank.
func whyRanked(
	c domain.CuratedCandidate,
	h history,
) string {
	topic := ""
	if len(c.Item.Categories) > 0 {
		topic = c.Item.Categories[0]
	}
	switch {
	case h.topicN >= minSignals && h.topicRate >= likedRate:
		return fmt.Sprintf("You often open %s items", topic)
	case h.feedN >= minSignals && h.feedRate >= likedRate:
		return fmt.Sprintf("You often open items from %s", c.FeedTitle)
	case h.feedN >= minSignals && h.feedRate <= dislikedRate,
		h.topicN >= minSignals && h.topicRate <= dislikedRate:
		return "You usually skip this source or topic, so it ranks low"
	}
	return fmt.Sprintf("New from %s", c.FeedTitle)
}

// rankCurated scores and orders every candidate, best first.
func rankCurated(
	cands []domain.CuratedCandidate,
	feeds map[uuid.UUID]domain.SignalStat,
	topics map[string]domain.SignalStat,
	now time.Time,
) []domain.CuratedItem {
	out := make([]domain.CuratedItem, len(cands))
	for i, c := range cands {
		h := historyScore(c.Item, feeds, topics)
		age := math.Max(now.Sub(c.Item.PublishedAt).Hours(), 0)
		score := h.base * math.Pow(half, age/halfLife.Hours())
		if c.Item.ExpiresAt != nil && c.Item.ExpiresAt.Sub(now) <= LastChanceWindow {
			score += lastChanceBoost
		}
		out[i] = domain.CuratedItem{
			CuratedCandidate: c,
			Score:            score,
			Why:              whyRanked(c, h),
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Score > out[b].Score })
	return out
}

// ListCuratedFeed returns up to limit unread items ranked from the user's
// open, read and dismiss history, each with the reason it ranked.
func (s *FeedService) ListCuratedFeed(
	ctx context.Context,
	userID string,
	limit int,
) ([]domain.CuratedItem, error) {
	items, _, err := s.ListCuratedPage(ctx, userID, limit, 0)
	return items, err
}

// ListCuratedPage returns the ranked items from offset on, at most limit, and
// whether more follow.
func (s *FeedService) ListCuratedPage(
	ctx context.Context,
	userID string,
	limit, offset int,
) ([]domain.CuratedItem, bool, error) {
	if limit <= 0 || limit > CuratedMaxCount {
		limit = TopItemsCount
	}
	now := time.Now().UTC()
	cands, err := s.items.ListCuratedCandidates(ctx, userID, curatedCandidates)
	if err != nil {
		return nil, false, err
	}
	feeds, topics, err := s.items.SignalStats(ctx, userID, now.Add(-rankingHistory))
	if err != nil {
		return nil, false, err
	}
	ranked := rankCurated(cands, feeds, topics, now)
	offset = max(offset, 0)
	if offset >= len(ranked) {
		return nil, false, nil
	}
	end := min(offset+limit, len(ranked))
	return ranked[offset:end], end < len(ranked), nil
}

// RecordItemSignal stores that the user opened, read or dismissed an item.
func (s *FeedService) RecordItemSignal(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
	kind string,
) error {
	switch kind {
	case domain.SignalOpened, domain.SignalRead, domain.SignalDismissed:
	default:
		return ErrInvalidSignalKind
	}
	return s.items.RecordSignal(ctx, userID, itemID, kind)
}

// UndismissItem brings back an item the user dismissed.
func (s *FeedService) UndismissItem(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
) error {
	return s.items.Undismiss(ctx, userID, itemID)
}

// expireLowScoring hides old unread items whose feed and topic the user keeps
// skipping, and returns how many it hid.
func (s *FeedService) expireLowScoring(ctx context.Context) (int64, error) {
	now := time.Now().UTC()
	users, err := s.items.ListSignalUsers(ctx, now.Add(-rankingHistory))
	if err != nil {
		return 0, err
	}
	var total int64
	for _, userID := range users {
		feeds, topics, statsErr := s.items.SignalStats(
			ctx, userID, now.Add(-rankingHistory),
		)
		if statsErr != nil {
			return total, statsErr
		}
		items, listErr := s.items.ListExpirableOlderThan(
			ctx, userID, now.Add(-lowScoreAge), expiryBatch,
		)
		if listErr != nil {
			return total, listErr
		}
		var ids []uuid.UUID
		for _, it := range items {
			if historyScore(it, feeds, topics).base < lowScoreBase {
				ids = append(ids, it.ID)
			}
		}
		n, expErr := s.items.ExpireIDs(ctx, ids)
		total += n
		if expErr != nil {
			return total, expErr
		}
	}
	return total, nil
}
