package mcp

import (
	"time"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
)

// Feed is an RSS/Atom, scrape or email-relay subscription.
type Feed struct {
	ID                  string `json:"id"`
	URL                 string `json:"url"`
	Title               string `json:"title"`
	LastFetchedAt       string `json:"last_fetched_at,omitempty"`
	LastError           string `json:"last_error,omitempty"`
	CreatedAt           string `json:"created_at"`
	SourceType          string `json:"source_type"`
	ConsecutiveFailures int    `json:"consecutive_failures"`
	ExpiryDays          int    `json:"expiry_days"`
}

// Item is one ingested feed entry.
type Item struct {
	ID        string `json:"id"`
	FeedID    string `json:"feed_id"`
	Title     string `json:"title"`
	SourceURL string `json:"source_url"`
	// wide-text: MCP item JSON value from a single-item read.
	ContentHTML     string      `json:"content_html,omitempty"`
	PublishedAt     string      `json:"published_at,omitempty"`
	ReadAt          string      `json:"read_at,omitempty"`
	Bookmarked      bool        `json:"bookmarked"`
	IngestError     string      `json:"ingest_error,omitempty"`
	CreatedAt       string      `json:"created_at"`
	ReadProgressPct int         `json:"read_progress_pct"`
	HasContent      bool        `json:"has_content"`
	Categories      []string    `json:"categories"`
	FilteredAt      string      `json:"filtered_at,omitempty"`
	FilterRule      *FilterRule `json:"filter_rule,omitempty"`
	RestoredAt      string      `json:"restored_at,omitempty"`
	ExpiredAt       string      `json:"expired_at,omitempty"`
	ExpiresAt       string      `json:"expires_at,omitempty"`
}

// FilterRule hides matching items from the inbox.
type FilterRule struct {
	ID            string `json:"id"`
	FeedID        string `json:"feed_id,omitempty"`
	Kind          string `json:"kind"`
	Value         string `json:"value"`
	CreatedAt     string `json:"created_at"`
	FilteredCount int    `json:"filtered_count"`
}

// FilterRuleSuggestion proposes a category rule for one feed.
type FilterRuleSuggestion struct {
	FeedID    string  `json:"feed_id"`
	FeedTitle string  `json:"feed_title"`
	FeedURL   string  `json:"feed_url"`
	Category  string  `json:"category"`
	ItemCount int     `json:"item_count"`
	ReadCount int     `json:"read_count"`
	ReadRate  float64 `json:"read_rate"`
}

// DropSuggestion proposes unsubscribing from a feed.
type DropSuggestion struct {
	FeedID              string `json:"feed_id"`
	FeedTitle           string `json:"feed_title"`
	FeedURL             string `json:"feed_url"`
	Reason              string `json:"reason"`
	ConsecutiveFailures int    `json:"consecutive_failures"`
	LastError           string `json:"last_error,omitempty"`
	ItemCount           int    `json:"item_count"`
	DismissedCount      int    `json:"dismissed_count"`
}

// CuratedItem is an unread item ranked from the caller's history.
type CuratedItem struct {
	Item    Item   `json:"item"`
	Source  string `json:"source"`
	Summary string `json:"summary"`
	Why     string `json:"why"`
}

type ListFeedsResponse struct {
	Feeds []Feed `json:"feeds"`
}

type ListFeedItemsResponse struct {
	Items   []Item `json:"items"`
	HasMore bool   `json:"has_more"`
}

type GetFeedItemResponse struct {
	Item Item `json:"item"`
}

type ListFilterRulesResponse struct {
	Rules []FilterRule `json:"rules"`
}

type GetFilterRuleSuggestionsResponse struct {
	Suggestions []FilterRuleSuggestion `json:"suggestions"`
}

type ListCuratedFeedResponse struct {
	Items   []CuratedItem `json:"items"`
	HasMore bool          `json:"has_more"`
}

type GetDropSuggestionsResponse struct {
	Suggestions []DropSuggestion `json:"suggestions"`
}

func feedFrom(f domain.Feed) Feed {
	lastFetched := ""
	if f.LastFetchedAt != nil {
		lastFetched = f.LastFetchedAt.Format(time.RFC3339)
	}
	lastError := ""
	if f.LastError != nil {
		lastError = *f.LastError
	}
	return Feed{
		ID:                  f.ID.String(),
		URL:                 f.URL,
		Title:               f.Title,
		LastFetchedAt:       lastFetched,
		LastError:           lastError,
		CreatedAt:           f.CreatedAt.Format(time.RFC3339),
		SourceType:          f.SourceType,
		ConsecutiveFailures: f.ConsecutiveFailures,
		ExpiryDays:          f.ExpiryDays,
	}
}

func itemFrom(item domain.Item) Item {
	readAt := ""
	if item.ReadAt != nil {
		readAt = item.ReadAt.Format(time.RFC3339)
	}
	ingestError := ""
	if item.IngestError != nil {
		ingestError = *item.IngestError
	}
	publishedAt := ""
	if !item.PublishedAt.IsZero() {
		publishedAt = item.PublishedAt.Format(time.RFC3339)
	}
	var filterRule *FilterRule
	if item.FilterRule != nil {
		rule := filterRuleFrom(*item.FilterRule)
		filterRule = &rule
	}
	categories := item.Categories
	if categories == nil {
		categories = []string{}
	}
	return Item{
		ID:              item.ID.String(),
		FeedID:          item.FeedID.String(),
		Title:           item.Title,
		SourceURL:       item.SourceURL,
		ContentHTML:     item.ContentHTML,
		PublishedAt:     publishedAt,
		ReadAt:          readAt,
		Bookmarked:      item.Bookmarked,
		IngestError:     ingestError,
		CreatedAt:       item.CreatedAt.Format(time.RFC3339),
		ReadProgressPct: item.ReadProgressPct,
		HasContent:      item.HasContent,
		Categories:      categories,
		FilteredAt:      formatOptionalTime(item.FilteredAt),
		FilterRule:      filterRule,
		RestoredAt:      formatOptionalTime(item.RestoredAt),
		ExpiredAt:       formatOptionalTime(item.ExpiredAt),
		ExpiresAt:       formatOptionalTime(item.ExpiresAt),
	}
}

func formatOptionalTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}

func filterRuleFrom(r domain.FilterRule) FilterRule {
	kind := "FILTER_RULE_KIND_TITLE"
	if r.Kind == domain.FilterRuleKindCategory {
		kind = "FILTER_RULE_KIND_CATEGORY"
	}
	feedID := ""
	if r.FeedID != nil {
		feedID = r.FeedID.String()
	}
	return FilterRule{
		ID:            r.ID.String(),
		FeedID:        feedID,
		Kind:          kind,
		Value:         r.Value,
		CreatedAt:     r.CreatedAt.Format(time.RFC3339),
		FilteredCount: r.FilteredCount,
	}
}

func filterRuleSuggestionFrom(s domain.FilterRuleSuggestion) FilterRuleSuggestion {
	return FilterRuleSuggestion{
		FeedID:    s.FeedID.String(),
		FeedTitle: s.FeedTitle,
		FeedURL:   s.FeedURL,
		Category:  s.Category,
		ItemCount: s.ItemCount,
		ReadCount: s.ReadCount,
		ReadRate:  float64(s.ReadCount) / float64(s.ItemCount),
	}
}

func dropSuggestionFrom(s domain.DropSuggestion) DropSuggestion {
	return DropSuggestion{
		FeedID:              s.FeedID.String(),
		FeedTitle:           s.FeedTitle,
		FeedURL:             s.FeedURL,
		Reason:              s.Reason,
		ConsecutiveFailures: s.ConsecutiveFailures,
		LastError:           s.LastError,
		ItemCount:           s.ItemCount,
		DismissedCount:      s.DismissedCount,
	}
}

func curatedItemFrom(it domain.CuratedItem) CuratedItem {
	return CuratedItem{
		Item:    itemFrom(it.Item),
		Source:  it.FeedTitle,
		Summary: it.Summary,
		Why:     it.Why,
	}
}
