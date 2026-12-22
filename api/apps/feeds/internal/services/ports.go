package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/internal/models"
	"tools.xdoubleu.com/apps/feeds/internal/repositories"
	sharedmodels "tools.xdoubleu.com/internal/models"
)

// subscriptionStore manages users' subscriptions.
type subscriptionStore interface {
	List(ctx context.Context, userID string) ([]models.Feed, error)
	GetByID(ctx context.Context, userID string, id uuid.UUID) (*models.Feed, error)
	GetByInboundTokenHash(ctx context.Context, hash string) (*models.Feed, error)
	Insert(ctx context.Context, feed models.Feed) (*models.Feed, error)
	Update(
		ctx context.Context,
		userID string,
		id uuid.UUID,
		title string,
		expiryDays *int,
	) error
	Delete(ctx context.Context, userID string, id uuid.UUID) error
}

// subscriptionLister is the one subscription read DailyEmailService makes.
type subscriptionLister interface {
	List(ctx context.Context, userID string) ([]models.Feed, error)
}

// pollStore is the storage for polling feeds and tracking their health.
type pollStore interface {
	ListAll(ctx context.Context) ([]models.Feed, error)
	ListUnhealthy(ctx context.Context) ([]models.Feed, error)
	SetFetchResult(
		ctx context.Context,
		id uuid.UUID,
		etag, lastModified, fetchErr *string,
	) (*models.Feed, error)
	MarkNotified(ctx context.Context, id uuid.UUID) error
	ClearNotified(ctx context.Context, id uuid.UUID) error
}

// dropSuggestionStore finds and dismisses feeds worth dropping.
type dropSuggestionStore interface {
	ListDropSuggestions(
		ctx context.Context, userID string, c models.DropCriteria,
	) ([]models.DropSuggestion, error)
	DismissDropSuggestion(ctx context.Context, userID string, feedID uuid.UUID) error
}

// itemReader reads a user's items and their statistics.
type itemReader interface {
	CountUnread(ctx context.Context, userID string) (int, error)
	GetByIDForUser(
		ctx context.Context, userID string, itemID uuid.UUID,
	) (*models.Item, error)
	ItemsPerDay(
		ctx context.Context, userID string, since time.Time,
	) ([]models.DayCount, error)
	ListByUser(
		ctx context.Context,
		userID string,
		limit, offset int32,
		unreadOnly bool,
		feedID *uuid.UUID,
		bookmarkedOnly bool,
	) ([]models.Item, bool, error)
	ListEngaged(ctx context.Context, userID string) ([]models.EngagedItem, error)
	ListExpiredByUser(
		ctx context.Context,
		userID string,
		limit, offset int32,
		feedID *uuid.UUID,
	) ([]models.Item, bool, error)
	ListFilteredByUser(
		ctx context.Context,
		userID string,
		limit, offset int32,
		feedID *uuid.UUID,
	) ([]models.Item, bool, error)
	Stats(ctx context.Context, userID string) ([]models.FeedStats, error)
}

// itemStateStore changes a user's state on an item.
type itemStateStore interface {
	Restore(
		ctx context.Context, userID string, itemID uuid.UUID, contentHTML string,
	) (*models.Item, error)
	RestoreExpired(
		ctx context.Context, userID string, itemID uuid.UUID,
	) (*models.Item, error)
	Update(
		ctx context.Context,
		userID string,
		itemID uuid.UUID,
		read, bookmarked *bool,
		readProgressPct *int32,
	) (*models.Item, error)
}

// itemIngester is the storage for ingesting polled items.
type itemIngester interface {
	ExistingTitles(
		ctx context.Context, feedID uuid.UUID, titles []string,
	) (map[string]bool, error)
	FillMissingCategories(
		ctx context.Context, feedID uuid.UUID, categories map[string][]string,
	) error
	FilterNewGUIDs(
		ctx context.Context, feedID uuid.UUID, guids []string,
	) ([]string, error)
	Insert(ctx context.Context, item models.Item) error
	InsertMany(ctx context.Context, items []models.Item) error
	RecentPublishedAt(
		ctx context.Context, feedID uuid.UUID, limit int,
	) ([]time.Time, error)
}

// rankingStore holds the signals and candidates used to rank items.
type rankingStore interface {
	ListCuratedCandidates(
		ctx context.Context, userID string, limit int,
	) ([]models.CuratedCandidate, error)
	ListSignalUsers(ctx context.Context, since time.Time) ([]string, error)
	RecordSignal(
		ctx context.Context, userID string, itemID uuid.UUID, kind string,
	) error
	SignalStats(
		ctx context.Context, userID string, since time.Time,
	) (map[uuid.UUID]models.SignalStat, map[string]models.SignalStat, error)
}

// expiryStore expires old items and picks those for the digest.
type expiryStore interface {
	DigestLastChance(
		ctx context.Context, limit int, window time.Duration,
	) ([]models.DigestItem, error)
	DigestNewest(ctx context.Context, limit int) ([]models.DigestItem, error)
	ExpireDue(ctx context.Context) (int64, error)
	ExpireIDs(ctx context.Context, ids []uuid.UUID) (int64, error)
	ListExpirableOlderThan(
		ctx context.Context, userID string, cutoff time.Time, limit int,
	) ([]models.Item, error)
}

// FeedStores are the feed storage roles FeedService needs.
type FeedStores struct {
	Subscriptions subscriptionStore
	Polling       pollStore
	Drops         dropSuggestionStore
}

// ItemStores are the item storage roles FeedService needs.
type ItemStores struct {
	Reader  itemReader
	State   itemStateStore
	Ingest  itemIngester
	Ranking rankingStore
	Expiry  expiryStore
}

var (
	_ subscriptionStore   = (*repositories.FeedsRepository)(nil)
	_ subscriptionLister  = (*repositories.FeedsRepository)(nil)
	_ pollStore           = (*repositories.FeedsRepository)(nil)
	_ dropSuggestionStore = (*repositories.FeedsRepository)(nil)
	_ itemReader          = (*repositories.ItemsRepository)(nil)
	_ itemStateStore      = (*repositories.ItemsRepository)(nil)
	_ itemIngester        = (*repositories.ItemsRepository)(nil)
	_ rankingStore        = (*repositories.ItemsRepository)(nil)
	_ expiryStore         = (*repositories.ItemsRepository)(nil)
)

// filterRulesStore is the filter-rule storage surface FeedService needs.
type filterRulesStore interface {
	Create(
		ctx context.Context,
		userID string,
		feedID *uuid.UUID,
		kind, value string,
	) (*models.FilterRule, error)
	Delete(ctx context.Context, userID string, id uuid.UUID) error
	DismissSuggestion(
		ctx context.Context, userID string, feedID uuid.UUID, category string,
	) error
	ListByUser(ctx context.Context, userID string) ([]models.FilterRule, error)
	ListForFeed(
		ctx context.Context, userID string, feedID uuid.UUID,
	) ([]models.FilterRule, error)
	ListSuggestions(
		ctx context.Context, userID string, c models.SuggestionCriteria,
	) ([]models.FilterRuleSuggestion, error)
}

// userLookup resolves a feed owner for problem emails.
type userLookup interface {
	GetByID(ctx context.Context, id string) (*sharedmodels.User, error)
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
	ListDailyDue(ctx context.Context, day time.Time) ([]models.DailyRecipient, error)
	MarkDailySent(ctx context.Context, userID string, day time.Time) error
}

// topItemsLister returns a user's strong unread items for the daily email.
type topItemsLister interface {
	ListStrongItems(ctx context.Context, userID string) ([]models.Item, error)
}
