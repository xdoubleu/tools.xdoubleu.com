package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

// feedsStore is the feed storage surface FeedService needs.
type feedsStore interface {
	feedReader
	feedWriter
	dropSuggestions
}

// feedReader reads feeds.
type feedReader interface {
	List(ctx context.Context, userID string) ([]domain.Feed, error)
	ListAll(ctx context.Context) ([]domain.Feed, error)
	ListUnhealthy(ctx context.Context) ([]domain.Feed, error)
	GetByID(ctx context.Context, userID string, id uuid.UUID) (*domain.Feed, error)
	GetByInboundTokenHash(ctx context.Context, hash string) (*domain.Feed, error)
}

// feedWriter changes feeds.
type feedWriter interface {
	Insert(ctx context.Context, feed domain.Feed) (*domain.Feed, error)
	Update(
		ctx context.Context,
		userID string,
		id uuid.UUID,
		title string,
		expiryDays *int,
	) error
	Delete(ctx context.Context, userID string, id uuid.UUID) error
	SetFetchResult(
		ctx context.Context,
		id uuid.UUID,
		etag, lastModified, fetchErr *string,
	) (*domain.Feed, error)
	MarkNotified(ctx context.Context, id uuid.UUID) error
	ClearNotified(ctx context.Context, id uuid.UUID) error
}

// dropSuggestions suggests feeds to drop.
type dropSuggestions interface {
	ListDropSuggestions(
		ctx context.Context, userID string, c domain.DropCriteria,
	) ([]domain.DropSuggestion, error)
	DismissDropSuggestion(ctx context.Context, userID string, feedID uuid.UUID) error
}

// itemsStore is the item storage surface FeedService needs.
type itemsStore interface {
	itemReader
	itemIngest
	itemExpiry
	itemSignals
}

// itemReader reads items.
type itemReader interface {
	ListByUser(
		ctx context.Context,
		userID string,
		limit, offset int32,
		unreadOnly bool,
		feedID *uuid.UUID,
		bookmarkedOnly bool,
	) ([]domain.Item, bool, error)
	ListFilteredByUser(
		ctx context.Context,
		userID string,
		limit, offset int32,
		feedID *uuid.UUID,
	) ([]domain.Item, bool, error)
	ListEngaged(ctx context.Context, userID string) ([]domain.EngagedItem, error)
	ListCuratedCandidates(
		ctx context.Context, userID string, limit int,
	) ([]domain.CuratedCandidate, error)
	GetByIDForUser(
		ctx context.Context, userID string, itemID uuid.UUID,
	) (*domain.Item, error)
	CountUnread(ctx context.Context, userID string) (int, error)
	RecentPublishedAt(
		ctx context.Context, feedID uuid.UUID, limit int,
	) ([]time.Time, error)
}

// itemIngest adds fetched items.
type itemIngest interface {
	Insert(ctx context.Context, item domain.Item) error
	InsertMany(ctx context.Context, items []domain.Item) error
	FilterNewGUIDs(
		ctx context.Context, feedID uuid.UUID, guids []string,
	) ([]string, error)
	ExistingTitles(
		ctx context.Context, feedID uuid.UUID, titles []string,
	) (map[string]bool, error)
	FillMissingCategories(
		ctx context.Context, feedID uuid.UUID, categories map[string][]string,
	) error
	Update(
		ctx context.Context,
		userID string,
		itemID uuid.UUID,
		read, bookmarked *bool,
		readProgressPct *int32,
	) (*domain.Item, error)
}

// itemExpiry expires and restores items.
type itemExpiry interface {
	ExpireDue(ctx context.Context) (int64, error)
	ExpireIDs(ctx context.Context, ids []uuid.UUID) (int64, error)
	ListExpiredByUser(
		ctx context.Context,
		userID string,
		limit, offset int32,
		feedID *uuid.UUID,
	) ([]domain.Item, bool, error)
	ListExpirableOlderThan(
		ctx context.Context, userID string, cutoff time.Time, limit int,
	) ([]domain.Item, error)
	Restore(
		ctx context.Context, userID string, itemID uuid.UUID, contentHTML string,
	) (*domain.Item, error)
	RestoreExpired(
		ctx context.Context, userID string, itemID uuid.UUID,
	) (*domain.Item, error)
}

// itemSignals records and reports how items are read.
type itemSignals interface {
	RecordSignal(
		ctx context.Context, userID string, itemID uuid.UUID, kind string,
	) error
	SignalStats(
		ctx context.Context, userID string, since time.Time,
	) (map[uuid.UUID]domain.SignalStat, map[string]domain.SignalStat, error)
	ListSignalUsers(ctx context.Context, since time.Time) ([]string, error)
	Stats(ctx context.Context, userID string) ([]domain.FeedStats, error)
	ItemsPerDay(
		ctx context.Context, userID string, since time.Time,
	) ([]domain.DayCount, error)
	DigestLastChance(
		ctx context.Context, limit int, window time.Duration,
	) ([]domain.DigestItem, error)
	DigestNewest(ctx context.Context, limit int) ([]domain.DigestItem, error)
}

// filterRulesStore is the filter-rule storage surface FeedService needs.
type filterRulesStore interface {
	Create(
		ctx context.Context,
		userID string,
		feedID *uuid.UUID,
		kind, value string,
	) (*domain.FilterRule, error)
	Delete(ctx context.Context, userID string, id uuid.UUID) error
	DismissSuggestion(
		ctx context.Context, userID string, feedID uuid.UUID, category string,
	) error
	ListByUser(ctx context.Context, userID string) ([]domain.FilterRule, error)
	ListForFeed(
		ctx context.Context, userID string, feedID uuid.UUID,
	) ([]domain.FilterRule, error)
	ListSuggestions(
		ctx context.Context, userID string, c domain.SuggestionCriteria,
	) ([]domain.FilterRuleSuggestion, error)
}

// userLookup resolves a feed owner for problem emails.
type userLookup interface {
	GetByID(ctx context.Context, id string) (*shareddomain.User, error)
}

// ReceivedMail fetches the body of an email Resend received for an alias.
type ReceivedMail interface {
	// HTML returns the email's HTML body, or its text part wrapped for display.
	HTML(ctx context.Context, emailID string) (string, error)
}

// emailPreferencesStore is the email opt-out storage DailyEmailService needs.
type emailPreferencesStore interface {
	DailyEmailEnabled(ctx context.Context, userID string) (bool, error)
	SetDailyEmail(ctx context.Context, userID string, enabled bool) error
	UnsubscribeByToken(ctx context.Context, token string) (bool, error)
	ListDailyDue(ctx context.Context, day time.Time) ([]domain.DailyRecipient, error)
	MarkDailySent(ctx context.Context, userID string, day time.Time) error
}

// topItemsLister returns a user's strong unread items for the daily email.
type topItemsLister interface {
	ListStrongItems(ctx context.Context, userID string) ([]domain.Item, error)
}
