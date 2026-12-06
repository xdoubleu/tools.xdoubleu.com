package models

import (
	"time"

	"github.com/google/uuid"
)

// FeedSourceRSS/Email/Scrape are the Feed.SourceType values. RSS and scrape
// feeds are polled hourly (scrape feeds discover posts heuristically); email
// feeds are populated by the Resend inbound webhook and never polled.
const (
	FeedSourceRSS    = "rss"
	FeedSourceEmail  = "email"
	FeedSourceScrape = "scrape"
)

// Feed is an RSS/Atom, scrape or email-relay subscription (feeds.feeds).
type Feed struct {
	ID     uuid.UUID
	UserID string
	URL    string
	Title  string
	// SourceType is one of the FeedSource* constants.
	SourceType string
	// InboundToken is the SHA-256 hash of the email alias token; nil for
	// non-email feeds. The plaintext is returned once, at creation.
	InboundToken *string
	// ETag / LastModified are conditional-GET validators; nil until fetched.
	ETag          *string
	LastModified  *string
	LastFetchedAt *time.Time
	// LastError is the latest poll failure; nil when the last poll succeeded.
	LastError *string
	// ConsecutiveFailures counts unbroken poll failures.
	ConsecutiveFailures int
	// NotifiedAt marks an outstanding problem email; cleared on recovery so
	// at most one is outstanding.
	NotifiedAt *time.Time
	// ExpiryDays is how long an unread item lives after arrival before it
	// expires; 0 means never.
	ExpiryDays int
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Item is one ingested feed entry (feeds.items). Feeds are single-user, so
// read/bookmarked/dismissed state lives here.
type Item struct {
	ID        uuid.UUID
	FeedID    uuid.UUID
	GUID      string
	Title     string
	SourceURL string
	// ContentHTML is the article body, populated only by the single-item
	// read; list and update queries set HasContent instead.
	ContentHTML string
	// HasContent reports whether ContentHTML is non-empty, without reading it.
	HasContent bool
	// PublishedAt is the true publish date, used for ordering.
	PublishedAt time.Time
	// ReadAt is nil while unread.
	ReadAt *time.Time
	// Dismissed hides the item from the default view without deleting it.
	Dismissed  bool
	Bookmarked bool
	// ReadProgressPct is the furthest scroll reached (0-100), monotonic.
	ReadProgressPct int
	// Categories are the source's RSS categories or scraped card labels.
	Categories []string
	// IngestError is the latest ingest failure; the guid stays seen so it
	// is never retried automatically.
	IngestError *string
	// FilteredAt is set while a filter rule hides the item; FilteredRuleID is
	// that rule, nil once the rule is deleted.
	FilteredAt     *time.Time
	FilteredRuleID *uuid.UUID
	// FilterRule is the FilteredRuleID rule, loaded only by the filtered
	// listing.
	FilterRule *FilterRule
	// RestoredAt is set once the item was restored; no rule filters it again.
	RestoredAt *time.Time
	// ExpiredAt is set while an unread item sits in the Expired view.
	ExpiredAt *time.Time
	// ExpiresAt is when the item will expire; nil when it never will (read,
	// bookmarked, filtered, restored, expired or a feed that never expires).
	ExpiresAt *time.Time
	CreatedAt time.Time
}

// FilterRuleKindCategory/Title are the FilterRule.Kind values.
const (
	FilterRuleKindCategory = "category"
	FilterRuleKindTitle    = "title"
)

// FilterRule hides matching items from the inbox (feeds.filter_rules).
type FilterRule struct {
	ID     uuid.UUID
	UserID string
	// FeedID is nil for a rule covering all of the user's feeds.
	FeedID *uuid.UUID
	// Kind is one of the FilterRuleKind* constants. Value matches
	// case-insensitively: an exact category, or a title substring.
	Kind      string
	Value     string
	CreatedAt time.Time
	// FilteredCount is how many items the rule filters; set by list and
	// create only.
	FilteredCount int
}

// FilterRuleSuggestion is a feed category the user rarely reads.
type FilterRuleSuggestion struct {
	FeedID    uuid.UUID
	FeedTitle string
	FeedURL   string
	Category  string
	ItemCount int
	ReadCount int
}

// DigestItem is an unread item listed in the weekly digest.
type DigestItem struct {
	Title     string
	FeedTitle string
	URL       string
	ExpiresAt *time.Time
}

// DailyRecipient is a user due the daily email and the token in its
// unsubscribe link.
type DailyRecipient struct {
	UserID           string
	UnsubscribeToken string
}

// FeedStats aggregates one feed's posting cadence and read metrics.
type FeedStats struct {
	FeedID    uuid.UUID
	FeedTitle string
	ItemCount int
	// AvgIntervalHours is the mean gap between items; 0 below 2 items.
	AvgIntervalHours float64
	// ReadRate is the fraction (0-1) of items with read_at set.
	ReadRate float64
	// AvgReadProgressPct is the mean furthest-scroll-reached across items.
	AvgReadProgressPct float64
}

// DayCount is one bucket of a per-day ingested-item histogram.
type DayCount struct {
	Day   time.Time
	Count int
}

// EngagedItem is an item the user read, bookmarked or dismissed, without its
// body.
type EngagedItem struct {
	ID              uuid.UUID
	Title           string
	FeedTitle       string
	Categories      []string
	ReadAt          *time.Time
	Dismissed       bool
	Bookmarked      bool
	ReadProgressPct int
}

// ReadStat counts a feed's or category's recent items and how many of them
// the user read or bookmarked.
type ReadStat struct {
	Items      int
	Read       int
	Bookmarked int
}

// Signal kinds recorded per item for the curated feed.
const (
	SignalOpened    = "opened"
	SignalRead      = "read"
	SignalDismissed = "dismissed"
)

// SignalStat counts a feed's or topic's recorded signals by kind.
type SignalStat struct {
	Opened    int
	Read      int
	Dismissed int
}

// CuratedCandidate is an unread item with the text the curated feed shows.
type CuratedCandidate struct {
	Item      Item
	FeedTitle string
	Summary   string
}

// CuratedItem is a ranked candidate with the reason it ranked.
type CuratedItem struct {
	CuratedCandidate
	Score float64
	Why   string
}

// SuggestionCriteria bounds which feed categories the suggestions query returns.
type SuggestionCriteria struct {
	Since      time.Time
	MinItems   int
	MaxReadPct int
	// MaxCategoryLen (bytes) leaves out categories no rule could hold.
	MaxCategoryLen int
}

// Why a feed is suggested for dropping (DropSuggestion.Reason).
const (
	DropReasonFailing   = "failing"
	DropReasonDismissed = "dismissed"
)

// DropSuggestion is a feed the user could unsubscribe from: it keeps
// failing to poll, or they almost always dismiss its items.
type DropSuggestion struct {
	FeedID    uuid.UUID
	FeedTitle string
	FeedURL   string
	// Reason is one of the DropReason* constants; failing wins over dismissed.
	Reason              string
	ConsecutiveFailures int
	// LastError is empty unless the feed's last poll failed.
	LastError string
	// ItemCount and DismissedCount cover items published since the window start.
	ItemCount      int
	DismissedCount int
}

// DropCriteria bounds which feeds the drop suggestions query returns.
type DropCriteria struct {
	Since time.Time
	// MinFailures is the consecutive poll failures that make a feed failing.
	MinFailures int
	// MinItems and MinDismissedPct are the items since Since and the
	// percentage of them dismissed that make a feed mostly dismissed.
	MinItems        int
	MinDismissedPct int
}
