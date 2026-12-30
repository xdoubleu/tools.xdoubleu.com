package http

import (
	"net/url"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
)

// Item is an article, a paper or a newsletter that came in through a feed.
type Item struct {
	ID    string `json:"id"`
	Feed  string `json:"feed"`
	Title string `json:"title"`
	// The original, on http or https. Left out for a newsletter.
	Link        string     `json:"link,omitempty"`
	PublishedAt time.Time  `json:"publishedAt"`
	ArrivedAt   time.Time  `json:"arrivedAt"`
	ReadAt      *time.Time `json:"readAt,omitempty"`
	Bookmarked  bool       `json:"bookmarked"`
	Categories  []string   `json:"categories"       nullable:"false"`
	// When it leaves the stream unread; left out when it never does.
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	ExpiredAt  *time.Time `json:"expiredAt,omitempty"`
	FilteredAt *time.Time `json:"filteredAt,omitempty"`
	// The rule that hid it. Left out when nothing did, or the rule is gone.
	Rule *RuleMatch `json:"rule,omitempty"`
}

// Items is one page of a list.
type Items struct {
	Items []Item `json:"items" nullable:"false"`
	More  bool   `json:"more"`
}

// Article is an item with its text.
type Article struct {
	Item

	// As the feed sent it: make it safe before showing it. May be empty.
	ContentHTML string `json:"contentHtml"`
}

// StreamItem is an unread item, and why it is where it is.
type StreamItem struct {
	Item

	Source string `json:"source"`
	// How the text starts, without markup. May be empty.
	Summary string `json:"summary"`
	Why     string `json:"why"`
}

// Stream is one page of the stream, the best first.
type Stream struct {
	Items []StreamItem `json:"items" nullable:"false"`
	More  bool         `json:"more"`
}

// Subscription is a feed someone follows.
type Subscription struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"  enum:"rss,email,site"`
	Title string `json:"title"`
	// Left out for a newsletter.
	URL string `json:"url,omitempty"`
	// When something last came in, or was last looked for.
	FetchedAt *time.Time `json:"fetchedAt,omitempty"`
	// What went wrong the last time; left out when nothing did.
	LastError string `json:"lastError,omitempty"`
	// Unread items leave the stream after this many days; 0 means never.
	ExpiryDays int `json:"expiryDays"`
}

// NewSubscription is a feed someone just started to follow.
type NewSubscription struct {
	Subscription

	// Where a newsletter has to be sent. It can't be asked for again.
	Address string `json:"address,omitempty"`
}

// Stats is how often a feed has something new, and how much of it gets read.
type Stats struct {
	Feed  string `json:"feed"`
	Items int    `json:"items"`
	// From 0 to 1.
	ReadRate float64 `json:"readRate"`
	// Hours between two items; 0 when there are fewer than two.
	Interval float64 `json:"interval"`
}

// UnhealthyFeed is a feed of anyone that fails.
type UnhealthyFeed struct {
	Title     string `json:"title"`
	URL       string `json:"url,omitempty"`
	LastError string `json:"lastError"`
	Failures  int    `json:"failures"`
}

// RuleMatch is what a rule hides.
type RuleMatch struct {
	// Left out when it goes for all feeds.
	Feed string `json:"feed,omitempty"`
	// A category matches as a whole, a title when it has the value in it.
	Kind  string `json:"kind"  enum:"category,title"`
	Value string `json:"value"`
}

// Rule hides items from the stream.
type Rule struct {
	RuleMatch

	ID string `json:"id"`
	// How many items it hides.
	Hidden int `json:"hidden"`
}

// SuggestedRule is a category of a feed that hardly gets read.
type SuggestedRule struct {
	Feed string `json:"feed"`
	// The feed's title, or its address when it has none.
	Name     string `json:"name"`
	Category string `json:"category"`
	Items    int    `json:"items"`
	Read     int    `json:"read"`
}

// SuggestedDrop is a feed that may as well go.
type SuggestedDrop struct {
	Feed      string `json:"feed"`
	Reason    string `json:"reason"    enum:"failing,dismissed"`
	Failures  int    `json:"failures"`
	Items     int    `json:"items"`
	Dismissed int    `json:"dismissed"`
}

// Settings are someone's own.
type Settings struct {
	// A morning email with the best unread items.
	DailyEmail bool `json:"dailyEmail"`
	// An email when a feed breaks or goes quiet.
	ProblemEmail bool `json:"problemEmail"`
}

// webLink keeps only addresses a browser may open: they come from other sites.
func webLink(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.String()
}

func orEmpty(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

func feedID(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func itemFrom(i domain.Item) Item {
	var rule *RuleMatch
	if i.FilterRule != nil {
		rule = new(matchFrom(*i.FilterRule))
	}
	return Item{
		ID:          i.ID.String(),
		Feed:        i.FeedID.String(),
		Title:       i.Title,
		Link:        webLink(i.SourceURL),
		PublishedAt: i.PublishedAt,
		ArrivedAt:   i.CreatedAt,
		ReadAt:      i.ReadAt,
		Bookmarked:  i.Bookmarked,
		Categories:  listOf(i.Categories, func(name string) string { return name }),
		ExpiresAt:   i.ExpiresAt,
		ExpiredAt:   i.ExpiredAt,
		FilteredAt:  i.FilteredAt,
		Rule:        rule,
	}
}

func streamItemFrom(i domain.CuratedItem) StreamItem {
	return StreamItem{
		Item: itemFrom(i.Item), Source: i.FeedTitle, Summary: i.Summary, Why: i.Why,
	}
}

func subscriptionFrom(f domain.Feed) Subscription {
	kind := f.SourceType
	if kind == domain.FeedSourceScrape {
		kind = "site"
	}
	return Subscription{
		ID:         f.ID.String(),
		Kind:       kind,
		Title:      f.Title,
		URL:        webLink(f.URL),
		FetchedAt:  f.LastFetchedAt,
		LastError:  orEmpty(f.LastError),
		ExpiryDays: f.ExpiryDays,
	}
}

func statsFrom(s domain.FeedStats) Stats {
	return Stats{
		Feed: s.FeedID.String(), Items: s.ItemCount,
		ReadRate: s.ReadRate, Interval: s.AvgIntervalHours,
	}
}

func unhealthyFrom(f domain.Feed) UnhealthyFeed {
	return UnhealthyFeed{
		Title: f.Title, URL: webLink(f.URL),
		LastError: orEmpty(f.LastError), Failures: f.ConsecutiveFailures,
	}
}

func matchFrom(r domain.FilterRule) RuleMatch {
	return RuleMatch{Feed: feedID(r.FeedID), Kind: r.Kind, Value: r.Value}
}

func ruleFrom(r domain.FilterRule) Rule {
	return Rule{RuleMatch: matchFrom(r), ID: r.ID.String(), Hidden: r.FilteredCount}
}

func suggestedRuleFrom(s domain.FilterRuleSuggestion) SuggestedRule {
	name := s.FeedTitle
	if name == "" {
		name = s.FeedURL
	}
	return SuggestedRule{
		Feed: s.FeedID.String(), Name: name, Category: s.Category,
		Items: s.ItemCount, Read: s.ReadCount,
	}
}

func suggestedDropFrom(s domain.DropSuggestion) SuggestedDrop {
	return SuggestedDrop{
		Feed: s.FeedID.String(), Reason: s.Reason, Failures: s.ConsecutiveFailures,
		Items: s.ItemCount, Dismissed: s.DismissedCount,
	}
}

// listOf converts a list; an empty one becomes [], not null.
func listOf[In, Out any](in []In, convert func(In) Out) []Out {
	out := make([]Out, len(in))
	for i, item := range in {
		out[i] = convert(item)
	}
	return out
}
