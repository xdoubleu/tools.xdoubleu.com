package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/platform/api/push"
)

// feedsStore is the feed storage surface FeedService needs.
type feedsStore interface {
	List(ctx context.Context, userID string) ([]domain.Feed, error)
	ListAll(ctx context.Context) ([]domain.Feed, error)
	ListUnhealthy(ctx context.Context) ([]domain.Feed, error)
	ListDropSuggestions(
		ctx context.Context, userID string, c domain.DropCriteria,
	) ([]domain.DropSuggestion, error)
	DismissDropSuggestion(ctx context.Context, userID string, feedID uuid.UUID) error
	GetByID(ctx context.Context, userID string, id uuid.UUID) (*domain.Feed, error)
	GetByInboundTokenHash(ctx context.Context, hash string) (*domain.Feed, error)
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

// itemsStore is the item storage surface FeedService needs.
type itemsStore interface {
	CountUnread(ctx context.Context, userID string) (int, error)
	DigestLastChance(
		ctx context.Context, limit int, window time.Duration,
	) ([]domain.DigestItem, error)
	DigestNewest(ctx context.Context, limit int) ([]domain.DigestItem, error)
	ExistingTitles(
		ctx context.Context, feedID uuid.UUID, titles []string,
	) (map[string]bool, error)
	ExpireDue(ctx context.Context) (int64, error)
	ExpireIDs(ctx context.Context, ids []uuid.UUID) (int64, error)
	FillMissingCategories(
		ctx context.Context, feedID uuid.UUID, categories map[string][]string,
	) error
	FilterNewGUIDs(
		ctx context.Context, feedID uuid.UUID, guids []string,
	) ([]string, error)
	GetByIDForUser(
		ctx context.Context, userID string, itemID uuid.UUID,
	) (*domain.Item, error)
	Insert(ctx context.Context, item domain.Item) error
	InsertMany(ctx context.Context, items []domain.Item) error
	ItemsPerDay(
		ctx context.Context, userID string, since time.Time,
	) ([]domain.DayCount, error)
	ListByUser(
		ctx context.Context,
		userID string,
		limit, offset int32,
		unreadOnly bool,
		feedID *uuid.UUID,
		bookmarkedOnly bool,
	) ([]domain.Item, bool, error)
	ListEngaged(ctx context.Context, userID string) ([]domain.EngagedItem, error)
	ListExpiredByUser(
		ctx context.Context,
		userID string,
		limit, offset int32,
		feedID *uuid.UUID,
	) ([]domain.Item, bool, error)
	ListFilteredByUser(
		ctx context.Context,
		userID string,
		limit, offset int32,
		feedID *uuid.UUID,
	) ([]domain.Item, bool, error)
	SearchByUser(
		ctx context.Context, userID, query string, limit int32,
	) ([]domain.Item, error)
	ListCuratedCandidates(
		ctx context.Context, userID string, limit int,
	) ([]domain.CuratedCandidate, error)
	ListExpirableOlderThan(
		ctx context.Context, userID string, cutoff time.Time, limit int,
	) ([]domain.Item, error)
	ListSignalUsers(ctx context.Context, since time.Time) ([]string, error)
	RecordSignal(
		ctx context.Context, userID string, itemID uuid.UUID, kind string,
	) error
	Undismiss(ctx context.Context, userID string, itemID uuid.UUID) error
	SignalStats(
		ctx context.Context, userID string, since time.Time,
	) (map[uuid.UUID]domain.SignalStat, map[string]domain.SignalStat, error)
	RecentPublishedAt(
		ctx context.Context, feedID uuid.UUID, limit int,
	) ([]time.Time, error)
	Restore(
		ctx context.Context, userID string, itemID uuid.UUID, contentHTML string,
	) (*domain.Item, error)
	RestoreExpired(
		ctx context.Context, userID string, itemID uuid.UUID,
	) (*domain.Item, error)
	Stats(ctx context.Context, userID string) ([]domain.FeedStats, error)
	Update(
		ctx context.Context,
		userID string,
		itemID uuid.UUID,
		read, bookmarked *bool,
		readProgressPct *int32,
	) (*domain.Item, error)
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

// Mail sends someone a mail in plain text. For someone who can't get any, it fails
// with connections.ErrNoMail.
type Mail interface {
	Mail(ctx context.Context, userID, subject, text string) error
}

// PushNotifier sends a Web Push notification to someone's subscribed devices.
type PushNotifier interface {
	Notify(ctx context.Context, userID string, n push.Notification) (int, error)
}

// ReceivedMail fetches the body of an email Resend received for an alias.
type ReceivedMail interface {
	// HTML returns the email's HTML body, or its text part wrapped for display.
	HTML(ctx context.Context, emailID string) (string, error)
}

// emailPreferencesStore is the email opt-out storage the services need.
type emailPreferencesStore interface {
	DailyEmailEnabled(ctx context.Context, userID string) (bool, error)
	SetDailyEmail(ctx context.Context, userID string, enabled bool) error
	ProblemEmailEnabled(ctx context.Context, userID string) (bool, error)
	SetProblemEmail(ctx context.Context, userID string, enabled bool) error
	// ListDailyDue returns the ids of the users due the email on day.
	ListDailyDue(ctx context.Context, day time.Time) ([]string, error)
	MarkDailySent(ctx context.Context, userID string, day time.Time) error
}

// topItemsLister returns a user's strong unread items for the daily email.
type topItemsLister interface {
	ListStrongItems(ctx context.Context, userID string) ([]domain.Item, error)
}
