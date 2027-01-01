//nolint:exhaustruct // sparse fixtures
package mcp

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
)

func TestFeedFrom(t *testing.T) {
	id := uuid.New()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	msg := "broken"
	got := feedFrom(domain.Feed{
		ID: id, URL: "https://example.com/feed", Title: "Example",
		SourceType: domain.FeedSourceRSS, LastFetchedAt: &at, LastError: &msg,
		ConsecutiveFailures: 3, ExpiryDays: 7, CreatedAt: at,
	})
	assert.Equal(t, id.String(), got.ID)
	assert.Equal(t, at.Format(time.RFC3339), got.LastFetchedAt)
	assert.Equal(t, msg, got.LastError)
	assert.Equal(t, 3, got.ConsecutiveFailures)

	empty := feedFrom(domain.Feed{CreatedAt: at})
	assert.Empty(t, empty.LastFetchedAt)
	assert.Empty(t, empty.LastError)
}

func TestItemFrom(t *testing.T) {
	id, feedID, ruleID := uuid.New(), uuid.New(), uuid.New()
	at := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	errMsg := "ingest failed"
	rule := &domain.FilterRule{
		ID: ruleID, FeedID: &feedID, Kind: domain.FilterRuleKindCategory,
		Value: "news", CreatedAt: at, FilteredCount: 4,
	}
	got := itemFrom(domain.Item{
		ID: id, FeedID: feedID, Title: "Story", SourceURL: "https://x",
		ContentHTML: "<p>x</p>", PublishedAt: at, ReadAt: &at, Bookmarked: true,
		IngestError: &errMsg, CreatedAt: at, ReadProgressPct: 55, HasContent: true,
		Categories: []string{"news"}, FilteredAt: &at, FilterRule: rule,
		RestoredAt: &at, ExpiredAt: &at, ExpiresAt: &at,
	})
	assert.Equal(t, id.String(), got.ID)
	assert.Equal(t, feedID.String(), got.FeedID)
	assert.Equal(t, "<p>x</p>", got.ContentHTML)
	assert.Equal(t, at.Format(time.RFC3339), got.PublishedAt)
	assert.Equal(t, at.Format(time.RFC3339), got.ReadAt)
	assert.Equal(t, errMsg, got.IngestError)
	requireRule := got.FilterRule
	if assert.NotNil(t, requireRule) {
		assert.Equal(t, "FILTER_RULE_KIND_CATEGORY", requireRule.Kind)
		assert.Equal(t, feedID.String(), requireRule.FeedID)
	}
	assert.Equal(t, at.Format(time.RFC3339), got.FilteredAt)
	assert.Equal(t, at.Format(time.RFC3339), got.RestoredAt)
	assert.Equal(t, at.Format(time.RFC3339), got.ExpiredAt)
	assert.Equal(t, at.Format(time.RFC3339), got.ExpiresAt)

	plain := itemFrom(domain.Item{ID: id, FeedID: feedID, CreatedAt: at})
	assert.Equal(t, []string{}, plain.Categories)
	assert.Empty(t, plain.PublishedAt)
	assert.Empty(t, plain.ReadAt)
	assert.Empty(t, plain.IngestError)
	assert.Nil(t, plain.FilterRule)
}

func TestFormatOptionalTime(t *testing.T) {
	assert.Empty(t, formatOptionalTime(nil))
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, at.Format(time.RFC3339), formatOptionalTime(&at))
}

func TestFilterRuleFrom(t *testing.T) {
	id, feedID := uuid.New(), uuid.New()
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seed := domain.FilterRule{
		ID: id, FeedID: &feedID, Kind: domain.FilterRuleKindTitle,
		Value: "x", CreatedAt: at, FilteredCount: 2,
	}
	got := filterRuleFrom(seed)
	assert.Equal(t, "FILTER_RULE_KIND_TITLE", got.Kind)
	assert.Equal(t, feedID.String(), got.FeedID)
	seed.Kind = domain.FilterRuleKindCategory
	seed.FeedID = nil
	got = filterRuleFrom(seed)
	assert.Equal(t, "FILTER_RULE_KIND_CATEGORY", got.Kind)
	assert.Empty(t, got.FeedID)
}

func TestSuggestionMappers(t *testing.T) {
	id := uuid.New()
	rule := filterRuleSuggestionFrom(domain.FilterRuleSuggestion{
		FeedID: id, FeedTitle: "T", FeedURL: "u", Category: "c",
		ItemCount: 10, ReadCount: 2,
	})
	assert.Equal(t, id.String(), rule.FeedID)
	assert.InEpsilon(t, 0.2, rule.ReadRate, 0.0001)

	drop := dropSuggestionFrom(domain.DropSuggestion{
		FeedID: id, FeedTitle: "T", FeedURL: "u", Reason: "failing",
		ConsecutiveFailures: 72, LastError: "down", ItemCount: 10,
		DismissedCount: 9,
	})
	assert.Equal(t, "down", drop.LastError)
	assert.Equal(t, 72, drop.ConsecutiveFailures)

	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	curated := curatedItemFrom(domain.CuratedItem{
		CuratedCandidate: domain.CuratedCandidate{
			Item:      domain.Item{ID: id, FeedID: id, Title: "Story", CreatedAt: at},
			FeedTitle: "Feed", Summary: "sum",
		},
		Score: 1.5, Why: "because",
	})
	assert.Equal(t, "Feed", curated.Source)
	assert.Equal(t, "sum", curated.Summary)
	assert.Equal(t, "because", curated.Why)
	assert.Equal(t, "Story", curated.Item.Title)
}
