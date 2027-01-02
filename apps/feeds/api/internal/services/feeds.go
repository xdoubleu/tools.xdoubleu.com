package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/google/uuid"
	"github.com/mmcdole/gofeed/v2"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/common/api/clients/connections"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/threading"
	"tools.xdoubleu.com/common/api/kit/webfetch"
	"tools.xdoubleu.com/common/api/push"
)

// ErrInvalidFeed is returned when a subscribed URL does not parse as RSS/Atom.
var ErrInvalidFeed = errors.New("url is not a valid RSS/Atom feed")

// ErrEmailFeedsNotConfigured is returned by CreateEmail when
// EMAIL_INBOUND_DOMAIN is unset.
var ErrEmailFeedsNotConfigured = errors.New(
	"email feeds are not configured (EMAIL_INBOUND_DOMAIN unset)",
)

// emailTokenBytes is the random byte length of an inbound alias token.
const emailTokenBytes = 32

// maxItemsPerPoll caps how many new items one poll ingests per feed (newest
// first); older overflow is marked seen without ingesting.
const maxItemsPerPoll = 20

// errorNotifyThreshold is the unbroken poll failures before a problem email.
const errorNotifyThreshold = 3

// quietCheckHistory is how many recent items feed the quiet-feed heuristic.
const quietCheckHistory = 6

// statsHistoryDays bounds the items-per-day histogram window.
const statsHistoryDays = 90

// A feed is quiet once it's gone quietGapMultiplier times its average posting
// gap without a new item, floored at quietMinGap for low-volume feeds.
const quietGapMultiplier = 3

const quietMinGap = 48 * time.Hour

// FeedService manages RSS/Atom, scrape and email-relay subscriptions,
// ingesting their items as self-contained feeds.items rows.
type FeedService struct {
	logger        *slog.Logger
	background    *threading.Background
	feeds         feedsStore
	items         itemsStore
	filterRules   filterRulesStore
	webFetch      webfetch.Client
	inboundDomain string
	mail          Mail
	webURL        string
	received      ReceivedMail
	emailPrefs    emailPreferencesStore
	push          PushNotifier
}

// NewFeedService constructs a FeedService. An empty inboundDomain disables
// CreateEmail; a nil received disables fetching inbound email bodies.
func NewFeedService(
	logger *slog.Logger,
	background *threading.Background,
	feeds feedsStore,
	items itemsStore,
	filterRules filterRulesStore,
	webFetchClient webfetch.Client,
	inboundDomain string,
	mail Mail,
	webURL string,
	received ReceivedMail,
) *FeedService {
	return &FeedService{
		logger:        logger,
		background:    background,
		feeds:         feeds,
		items:         items,
		filterRules:   filterRules,
		webFetch:      webFetchClient,
		inboundDomain: inboundDomain,
		mail:          mail,
		webURL:        webURL,
		received:      received,
		emailPrefs:    nil,
		push:          nil,
	}
}

// List returns the user's feeds.
func (s *FeedService) List(
	ctx context.Context,
	userID string,
) ([]domain.Feed, error) {
	return s.feeds.List(ctx, userID)
}

// ListView picks which items ListItems returns besides the default inbox.
type ListView int

const (
	// ViewInbox is the default: visible items, newest first.
	ViewInbox ListView = iota
	// ViewFiltered lists items filter rules hid, with their rule.
	ViewFiltered
	// ViewExpired lists items that expired.
	ViewExpired
)

// ListItems returns a page of the user's items, optionally restricted to one
// feed or to bookmarked items. A non-inbox view ignores unreadOnly and
// bookmarkedOnly.
func (s *FeedService) ListItems(
	ctx context.Context,
	userID string,
	limit, offset int32,
	unreadOnly bool,
	feedID *uuid.UUID,
	bookmarkedOnly bool,
	view ListView,
) ([]domain.Item, bool, error) {
	switch view {
	case ViewFiltered:
		return s.items.ListFilteredByUser(ctx, userID, limit, offset, feedID)
	case ViewExpired:
		return s.items.ListExpiredByUser(ctx, userID, limit, offset, feedID)
	case ViewInbox:
	}
	return s.items.ListByUser(
		ctx, userID, limit, offset, unreadOnly, feedID, bookmarkedOnly,
	)
}

// ListEngaged returns the user's read, bookmarked or dismissed items.
func (s *FeedService) ListEngaged(
	ctx context.Context,
	userID string,
) ([]domain.EngagedItem, error) {
	return s.items.ListEngaged(ctx, userID)
}

// SearchItems returns the user's items whose title contains query.
func (s *FeedService) SearchItems(
	ctx context.Context, userID, query string, limit int32,
) ([]domain.Item, error) {
	return s.items.SearchByUser(ctx, userID, query, limit)
}

// GetItem returns one of the user's items with its article body, which
// ListItems omits.
func (s *FeedService) GetItem(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
) (*domain.Item, error) {
	return s.items.GetByIDForUser(ctx, userID, itemID)
}

// CountUnread returns the user's unread item count across all feeds.
func (s *FeedService) CountUnread(ctx context.Context, userID string) (int, error) {
	return s.items.CountUnread(ctx, userID)
}

// Create validates the URL by fetching and parsing it, stores the feed and
// imports its contents in the background: the import can exceed the write
// timeout, and the poll-feeds job backfills if it's dropped.
// A non-blank title overrides the feed's own.
func (s *FeedService) Create(
	ctx context.Context,
	userID, rawURL, title string,
) (*domain.Feed, error) {
	canonical, err := canonicalURL(rawURL)
	if err != nil {
		return nil, err
	}

	res, err := s.webFetch.Get(ctx, canonical, fetchOptions(0, ""))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidFeed, err)
	}
	parsed, err := gofeed.NewParser().Parse(bytes.NewReader(res.Body))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidFeed, err)
	}
	if msg := arxivAPIError(
		itemPtrs(parsed.Items),
	); isArxivFeed(canonical) &&
		msg != "" {
		return nil, fmt.Errorf("%w: arXiv: %s", ErrInvalidFeed, msg)
	}

	//nolint:exhaustruct // fetch state starts empty; ids are DB-owned
	feed, err := s.feeds.Insert(ctx, domain.Feed{
		UserID: userID,
		URL:    canonical,
		Title:  titleOrDefault(title, parsed.Title),
	})
	if err != nil {
		return nil, err
	}

	// Off the request, not queued: a restart can drop it; poll-feeds backfills.
	importFeed := *feed
	s.background.Go(ctx, "feed-import", func(ctx context.Context) {
		s.processItems(ctx, importFeed, itemPtrs(parsed.Items))
		s.recordFetchResult(ctx, importFeed.ID, res, nil)
	})
	return feed, nil
}

// ErrEmailFeedHasURL is returned when an email feed is created with a URL.
var ErrEmailFeedHasURL = errors.New("url must be empty for an email feed")

// NewFeed is a CreateFeed request. Kind is a domain.FeedSource* value; any
// other value creates an RSS/Atom feed.
type NewFeed struct {
	Kind  string
	URL   string
	Title string
}

// CreateFeed creates a feed of in.Kind. InboundAddress is set only for an
// email feed, whose address is never available again.
func (s *FeedService) CreateFeed(
	ctx context.Context,
	userID string,
	in NewFeed,
) (*domain.Feed, string, error) {
	switch in.Kind {
	case domain.FeedSourceEmail:
		if in.URL != "" {
			return nil, "", ErrEmailFeedHasURL
		}
		return s.CreateEmail(ctx, userID, in.Title)
	case domain.FeedSourceScrape:
		feed, err := s.CreateScrape(ctx, userID, in.URL)
		return feed, "", err
	default:
		feed, err := s.Create(ctx, userID, in.URL, in.Title)
		return feed, "", err
	}
}

// CreateEmail mints an inbound email alias and stores the feed. The returned
// plaintext address is never available again (only its hash is stored).
func (s *FeedService) CreateEmail(
	ctx context.Context,
	userID string,
	title string,
) (*domain.Feed, string, error) {
	if s.inboundDomain == "" {
		return nil, "", ErrEmailFeedsNotConfigured
	}

	if title == "" {
		title = "Email newsletter"
	}

	raw := make([]byte, emailTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return nil, "", err
	}
	// Hex, not base64: some relays lowercase the recipient local-part.
	token := hex.EncodeToString(raw)
	h := sha256.Sum256([]byte(token))
	hash := hex.EncodeToString(h[:])

	//nolint:exhaustruct // fetch state starts empty; ids are DB-owned
	feed, err := s.feeds.Insert(ctx, domain.Feed{
		UserID:       userID,
		Title:        title,
		SourceType:   domain.FeedSourceEmail,
		InboundToken: &hash,
	})
	if err != nil {
		return nil, "", err
	}

	address := token + "@" + s.inboundDomain
	return feed, address, nil
}

// ingestEmail ingests one inbound email as an item, deduped on Resend's
// messageID. Failures are recorded on the feed rather than returned, since
// the webhook must still be acked so Resend doesn't retry forever.
func (s *FeedService) ingestEmail(
	ctx context.Context,
	feed domain.Feed,
	messageID, subject, htmlBody string,
) {
	guid := "mailto:" + feed.ID.String() + "/" + messageID
	//nolint:exhaustruct // read/dismissed/bookmarked/ingest_error start empty
	item := domain.Item{
		FeedID:      feed.ID,
		GUID:        guid,
		Title:       titleOrDefault(subject, "Email newsletter"),
		SourceURL:   guid,
		ContentHTML: htmlBody,
		PublishedAt: time.Now(),
	}
	markFiltered(&item, matchFilterRule(
		s.feedFilterRules(ctx, feed), feed.ID, item.Title, nil,
	))

	if err := s.items.Insert(ctx, item); err != nil {
		s.logger.WarnContext(ctx, "email feed ingest failed",
			"feedID", feed.ID, "messageID", messageID, "error", err)
		errStr := err.Error()
		s.recordFetchResultRaw(ctx, feed.ID, nil, nil, &errStr)
		return
	}

	s.recordFetchResultRaw(ctx, feed.ID, nil, nil, nil)
}

// recordEmailFetchFailure records a failure to retrieve an inbound email's
// body, surfaced like an ingestEmail failure.
func (s *FeedService) recordEmailFetchFailure(
	ctx context.Context,
	feedID uuid.UUID,
	fetchErr error,
) {
	errStr := fetchErr.Error()
	s.recordFetchResultRaw(ctx, feedID, nil, nil, &errStr)
}

// MaxExpiryDays bounds a feed's item lifetime.
const MaxExpiryDays = 3650

// ErrInvalidExpiryDays is returned for a negative or oversized lifetime.
var ErrInvalidExpiryDays = errors.New("expiry days must be 0-3650")

// Update changes the feed's title and, when expiryDays is non-nil, its item
// lifetime in days (0 = never).
func (s *FeedService) Update(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	title string,
	expiryDays *int,
) error {
	if expiryDays != nil && (*expiryDays < 0 || *expiryDays > MaxExpiryDays) {
		return ErrInvalidExpiryDays
	}
	return s.feeds.Update(ctx, userID, id, title, expiryDays)
}

// UpdateItem partially updates an item's state; nil fields are unchanged.
// readProgressPct is clamped to [0,100] and only ever increases.
func (s *FeedService) UpdateItem(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
	read, bookmarked *bool,
	readProgressPct *int32,
) (*domain.Item, error) {
	if readProgressPct != nil {
		clamped := clampPct(*readProgressPct)
		readProgressPct = &clamped
	}
	item, err := s.items.Update(
		ctx,
		userID,
		itemID,
		read,
		bookmarked,
		readProgressPct,
	)
	if err != nil {
		return nil, err
	}
	if read != nil && *read {
		if err = s.items.RecordSignal(
			ctx,
			userID,
			itemID,
			domain.SignalRead,
		); err != nil {
			return nil, err
		}
	}
	return item, nil
}

// maxPct is the upper clamp bound for a 0-100 percentage value.
const maxPct = 100

func clampPct(v int32) int32 {
	switch {
	case v < 0:
		return 0
	case v > maxPct:
		return maxPct
	default:
		return v
	}
}

// GetStats returns per-feed cadence/read stats plus an items-per-day
// histogram over the last statsHistoryDays.
func (s *FeedService) GetStats(
	ctx context.Context,
	userID string,
) ([]domain.FeedStats, []domain.DayCount, error) {
	stats, err := s.items.Stats(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	perDay, err := s.items.ItemsPerDay(
		ctx, userID, time.Now().AddDate(0, 0, -statsHistoryDays),
	)
	if err != nil {
		return nil, nil, err
	}
	return stats, perDay, nil
}

// Delete removes the feed and, via FK cascade, every item it ingested.
func (s *FeedService) Delete(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.feeds.Delete(ctx, userID, id)
}

// Refresh polls one feed synchronously and returns how many items it
// ingested; a no-op for push-only email feeds.
func (s *FeedService) Refresh(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) (int, error) {
	feed, err := s.feeds.GetByID(ctx, userID, id)
	if err != nil {
		return 0, err
	}
	if feed.SourceType == domain.FeedSourceEmail {
		return 0, nil
	}
	return s.pollFeed(ctx, *feed)
}

// StartRefresh polls one of the user's feeds off the request: a poll that is cut
// short can mark a post as failed, and that is never tried again.
func (s *FeedService) StartRefresh(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	feed, err := s.feeds.GetByID(ctx, userID, id)
	if err != nil || feed.SourceType == domain.FeedSourceEmail {
		return err
	}
	s.background.Go(ctx, "feed-refresh", func(ctx context.Context) {
		if _, pollErr := s.pollFeed(ctx, *feed); pollErr != nil {
			s.logger.WarnContext(
				ctx, "feed refresh failed", "feedID", id, "error", pollErr,
			)
		}
	})
	return nil
}

// pollConcurrency bounds how many feeds PollAll fetches at once.
const pollConcurrency = 5

// PollAll polls up to pollConcurrency feeds at once; per-feed failures are
// recorded, never abort.
func (s *FeedService) PollAll(
	ctx context.Context,
	logger *slog.Logger,
	onProgress func(processed, total int),
) error {
	feeds, err := s.feeds.ListAll(ctx)
	if err != nil {
		return err
	}

	var progressMu sync.Mutex
	var (
		pacer arxivPacer
		wg    sync.WaitGroup
		done  int
		sem   = make(chan struct{}, pollConcurrency)
	)
	for _, feed := range feeds {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return ctx.Err()
		}
		wg.Add(1)
		// goroutine: wg.Wait below waits for every poll
		go func(feed domain.Feed) {
			defer wg.Done()
			defer func() { <-sem }()
			if pacer.wait(ctx, feed.URL) != nil {
				return
			}
			if pollErr := s.pollFeedSpan(ctx, feed); pollErr != nil {
				logger.WarnContext(ctx, "feed poll failed",
					"feedID", feed.ID, "url", feed.URL, "error", pollErr)
			}
			progressMu.Lock()
			defer progressMu.Unlock()
			done++
			if onProgress != nil {
				onProgress(done, len(feeds))
			}
		}(feed)
	}
	wg.Wait()
	return ctx.Err()
}

// pollFeedSpan polls one feed under its own span, so each feed's identical
// per-feed queries are siblings of different parents and Sentry doesn't
// flag the whole run as an N+1.
func (s *FeedService) pollFeedSpan(ctx context.Context, feed domain.Feed) error {
	span := sentry.StartSpan(ctx, "feed.poll", sentry.WithDescription(feed.URL))
	defer span.Finish()
	_, err := s.pollFeed(span.Context(), feed)
	return err
}

// ListUnhealthy returns every failing feed across all users.
func (s *FeedService) ListUnhealthy(ctx context.Context) ([]domain.Feed, error) {
	return s.feeds.ListUnhealthy(ctx)
}

// ErrAdminRequired is returned when a non-admin calls an admin-only method.
var ErrAdminRequired = errors.New("admin access required")

// ListUnhealthyAs is ListUnhealthy for an admin caller; nil or any other
// role gets ErrAdminRequired.
func (s *FeedService) ListUnhealthyAs(
	ctx context.Context,
	caller *shareddomain.User,
) ([]domain.Feed, error) {
	if caller == nil || caller.Role != shareddomain.RoleAdmin {
		return nil, ErrAdminRequired
	}
	return s.ListUnhealthy(ctx)
}

// pollFeed fetches one feed (conditional GET) and ingests new items.
func (s *FeedService) pollFeed(
	ctx context.Context,
	feed domain.Feed,
) (int, error) {
	if feed.SourceType == domain.FeedSourceScrape {
		return s.pollScrapeFeed(ctx, feed)
	}

	opts := fetchOptions(0, "")
	if feed.ETag != nil {
		opts.ETag = *feed.ETag
	}
	if feed.LastModified != nil {
		opts.LastModified = *feed.LastModified
	}

	res, err := s.webFetch.Get(ctx, feed.URL, opts)
	if err != nil {
		s.recordFetchResult(ctx, feed.ID, nil, err)
		return 0, err
	}
	if res.NotModified {
		s.recordFetchResult(ctx, feed.ID, res, nil)
		return 0, nil
	}

	parsed, err := gofeed.NewParser().Parse(bytes.NewReader(res.Body))
	if err != nil {
		wrapped := fmt.Errorf("%w: %w", ErrInvalidFeed, err)
		s.recordFetchResult(ctx, feed.ID, nil, wrapped)
		return 0, wrapped
	}

	ingested := s.processItems(ctx, feed, itemPtrs(parsed.Items))
	s.recordFetchResult(ctx, feed.ID, res, nil)
	return ingested, nil
}

// processItems ingests unseen items newest first, capped at maxItemsPerPoll;
// overflow is marked seen so a huge backlog never floods the reader.
func (s *FeedService) processItems(
	ctx context.Context,
	feed domain.Feed,
	items []*gofeed.Item,
) int {
	// Newest first; unparsed dates last in feed order.
	ordered := make([]*gofeed.Item, len(items))
	copy(ordered, items)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i].Published, ordered[j].Published
		if a.IsZero() || b.IsZero() {
			return false
		}
		return a.After(b)
	})

	guids := make([]string, 0, len(ordered))
	byGUID := make(map[string]*gofeed.Item, len(ordered))
	arxiv := isArxivFeed(feed.URL)
	for _, item := range ordered {
		guid := feedItemGUID(arxiv, item)
		if guid == "" || byGUID[guid] != nil {
			continue
		}
		guids = append(guids, guid)
		byGUID[guid] = item
	}

	newGUIDs, err := s.items.FilterNewGUIDs(ctx, feed.ID, guids)
	if err != nil {
		s.logger.WarnContext(ctx, "feed guid filter failed",
			"feedID", feed.ID, "error", err)
		return 0
	}
	s.backfillCategories(ctx, feed.ID, guids, newGUIDs, func(guid string) []string {
		return normalizeCategories(categoryTerms(byGUID[guid].Categories))
	})
	rules := s.pollFilterRules(ctx, feed, newGUIDs)

	// Rows are built one by one (content fetches) and stored in one statement.
	batch := make([]domain.Item, 0, len(newGUIDs))
	for i, guid := range newGUIDs {
		if ctx.Err() != nil {
			break
		}
		if i >= maxItemsPerPoll {
			batch = append(
				batch,
				seenErrorItem(feed.ID, guid, "skipped: over per-poll cap"),
			)
			continue
		}
		batch = append(batch, s.buildOrErrorItem(ctx, feed, byGUID[guid], guid, rules))
	}
	// Detached so a cancelled poll still keeps the rows it already built.
	return s.storeItems(context.WithoutCancel(ctx), feed.ID, batch)
}

// storeItems upserts the batch in one statement and returns how many
// unfiltered items it stored. If the batch fails, rows go in one by one so
// a single bad row cannot starve the rest; stored rows are marked seen.
func (s *FeedService) storeItems(
	ctx context.Context,
	feedID uuid.UUID,
	batch []domain.Item,
) int {
	if len(batch) == 0 {
		return 0
	}
	if err := s.items.InsertMany(ctx, batch); err != nil {
		s.logger.WarnContext(ctx, "feed item batch store failed",
			"feedID", feedID, "items", len(batch), "error", err)
		ingested := 0
		for _, it := range batch {
			if insErr := s.items.Insert(ctx, it); insErr != nil {
				s.logger.WarnContext(ctx, "feed item store failed",
					"feedID", feedID, "guid", it.GUID, "error", insErr)
				continue
			}
			if isIngested(it) {
				ingested++
			}
		}
		return ingested
	}
	ingested := 0
	for _, it := range batch {
		if isIngested(it) {
			ingested++
		}
	}
	return ingested
}

// isIngested reports whether the row is a stored, unfiltered item.
func isIngested(it domain.Item) bool {
	return it.IngestError == nil && it.FilteredAt == nil
}

// buildOrErrorItem builds one feed item, or an error-only seen marker when
// that fails. The guid is marked seen regardless; RefreshFeed re-parses the
// live feed.
func (s *FeedService) buildOrErrorItem(
	ctx context.Context,
	feed domain.Feed,
	item *gofeed.Item,
	guid string,
	rules []domain.FilterRule,
) domain.Item {
	built, err := s.buildItem(ctx, feed, item, guid, rules)
	if err != nil {
		s.logger.WarnContext(ctx, "feed item ingest failed",
			"feedID", feed.ID, "guid", guid, "error", err)
		return seenErrorItem(feed.ID, guid, err.Error())
	}
	return *built
}

// buildItem resolves item content: embedded content, else the extracted
// linked page, else the RSS description. An item matching a filter rule
// keeps only embedded content, so it costs no fetch.
func (s *FeedService) buildItem(
	ctx context.Context,
	feed domain.Feed,
	item *gofeed.Item,
	guid string,
	rules []domain.FilterRule,
) (*domain.Item, error) {
	if isArxivFeed(feed.URL) {
		if id := arxivID(item); id != "" {
			return buildArxivItem(feed, item, id, guid, rules), nil
		}
	}
	if item.Link == "" {
		return nil, errors.New("feed item has no link")
	}
	canonical, err := canonicalURL(item.Link)
	if err != nil {
		return nil, err
	}

	title := item.Title
	categories := normalizeCategories(categoryTerms(item.Categories))
	rule := matchFilterRule(
		rules, feed.ID, titleOrDefault(title, canonical), categories,
	)
	html := feedItemHTML(item)
	if html == "" && rule == nil {
		html = s.fetchLinkedPageHTML(ctx, canonical, &title)
	}
	if html == "" && rule == nil {
		html = item.Description
	}
	title = titleOrDefault(title, canonical)

	//nolint:exhaustruct // read/dismissed/bookmarked/ingest_error start empty
	built := &domain.Item{
		FeedID:      feed.ID,
		GUID:        guid,
		Title:       title,
		SourceURL:   canonical,
		ContentHTML: html,
		PublishedAt: item.Published,
		Categories:  categories,
	}
	markFiltered(built, rule)
	return built, nil
}

// fetchLinkedPageHTML extracts the linked page, returning "" on any failure;
// it may also fill in a missing title.
func (s *FeedService) fetchLinkedPageHTML(
	ctx context.Context,
	sourceURL string,
	title *string,
) string {
	res, err := s.webFetch.Get(
		ctx, sourceURL,
		fetchOptions(maxArticleBytes, "text/html,application/xhtml+xml"),
	)
	if err != nil {
		s.logger.WarnContext(ctx, "feed item content fetch failed",
			"url", sourceURL, "error", err)
		return ""
	}
	if !isHTMLContentType(res.ContentType) {
		s.logger.WarnContext(ctx, "feed item content fetch returned non-HTML",
			"url", sourceURL, "contentType", res.ContentType)
		return ""
	}
	art, err := extractReadable(res.FinalURL, res.Body)
	if err != nil {
		s.logger.WarnContext(ctx, "feed item readability extraction failed",
			"url", sourceURL, "error", err)
		return ""
	}

	if strings.TrimSpace(*title) == "" {
		*title = art.Title
	}
	return art.HTML
}

// titleOrDefault returns the trimmed title, or fallback if blank.
func titleOrDefault(title, fallback string) string {
	if t := strings.TrimSpace(title); t != "" {
		return t
	}
	return fallback
}

// seenErrorItem is an error-only seen marker, no content.
func seenErrorItem(feedID uuid.UUID, guid, ingestErr string) domain.Item {
	//nolint:exhaustruct // this is an error-only seen marker, no content
	return domain.Item{
		FeedID:      feedID,
		GUID:        guid,
		IngestError: &ingestErr,
	}
}

// recordFetchResult persists poll outcome; res may be nil on failure.
func (s *FeedService) recordFetchResult(
	ctx context.Context,
	feedID uuid.UUID,
	res *webfetch.Result,
	fetchErr error,
) {
	var etag, lastModified, errStr *string
	if res != nil {
		if res.ETag != "" {
			etag = &res.ETag
		}
		if res.LastModified != "" {
			lastModified = &res.LastModified
		}
	}
	if fetchErr != nil {
		msg := fetchErr.Error()
		errStr = &msg
	}
	s.recordFetchResultRaw(ctx, feedID, etag, lastModified, errStr)
}

// recordFetchResultRaw persists a poll/ingest outcome and checks whether a
// problem email is due.
func (s *FeedService) recordFetchResultRaw(
	ctx context.Context,
	feedID uuid.UUID,
	etag, lastModified, fetchErr *string,
) {
	updated, err := s.feeds.SetFetchResult(ctx, feedID, etag, lastModified, fetchErr)
	if err != nil {
		s.logger.WarnContext(ctx, "feed fetch-result update failed",
			"feedID", feedID, "error", err)
		return
	}
	s.checkFeedHealth(ctx, *updated)
}

// checkFeedHealth sends a problem email (deduped via notified_at) when a
// feed crosses the failure threshold or looks quiet, and clears notified_at
// on recovery from either, since both share the one dedup column.
func (s *FeedService) checkFeedHealth(ctx context.Context, feed domain.Feed) {
	if feed.LastError != nil {
		if feed.ConsecutiveFailures >= errorNotifyThreshold && feed.NotifiedAt == nil {
			s.notifyProblem(ctx, feed, "failing to load: "+*feed.LastError)
		}
		return
	}

	times, err := s.items.RecentPublishedAt(ctx, feed.ID, quietCheckHistory)
	if err != nil {
		s.logger.WarnContext(ctx, "feed quiet-check lookup failed",
			"feedID", feed.ID, "error", err)
		return
	}

	minGap := quietMinGap
	if isArxivFeed(feed.URL) {
		minGap = arxivQuietMinGap
	}
	quiet := isFeedQuiet(times, time.Now(), minGap)
	switch {
	case quiet && feed.NotifiedAt == nil:
		s.notifyProblem(ctx, feed, "hasn't posted new content in longer than usual")
	case !quiet && feed.NotifiedAt != nil:
		if clearErr := s.feeds.ClearNotified(ctx, feed.ID); clearErr != nil {
			s.logger.WarnContext(ctx, "feed notified-clear failed",
				"feedID", feed.ID, "error", clearErr)
		}
	}
}

// minQuietHistory is the fewest items needed to establish a cadence.
const minQuietHistory = 3

// isFeedQuiet reports whether a feed has gone quiet relative to its own
// cadence, floored at minGap. times need not be sorted.
func isFeedQuiet(times []time.Time, now time.Time, minGap time.Duration) bool {
	if len(times) < minQuietHistory {
		return false
	}

	sorted := make([]time.Time, len(times))
	copy(sorted, times)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Before(sorted[j]) })

	var totalGap time.Duration
	for i := 1; i < len(sorted); i++ {
		totalGap += sorted[i].Sub(sorted[i-1])
	}
	avgGap := totalGap / time.Duration(len(sorted)-1)

	threshold := avgGap * quietGapMultiplier
	if threshold < minGap {
		threshold = minGap
	}

	latest := sorted[len(sorted)-1]
	return now.Sub(latest) > threshold
}

// notifyProblem mails the feed's owner. A mail that wasn't sent is tried again at
// the next poll.
func (s *FeedService) notifyProblem(
	ctx context.Context,
	feed domain.Feed,
	reason string,
) {
	if s.emailPrefs != nil {
		enabled, err := s.emailPrefs.ProblemEmailEnabled(ctx, feed.UserID)
		if err != nil {
			s.logger.WarnContext(ctx, "feed notify: preference lookup failed",
				"feedID", feed.ID, "error", err)
			return
		}
		if !enabled {
			if markErr := s.feeds.MarkNotified(ctx, feed.ID); markErr != nil {
				s.logger.WarnContext(ctx, "feed notify: mark-notified failed",
					"feedID", feed.ID, "error", markErr)
			}
			return
		}
	}
	title := titleOrDefault(feed.Title, feed.URL)
	err := s.mail.Mail(ctx, feed.UserID,
		fmt.Sprintf("Feed %q needs attention", title),
		fmt.Sprintf(
			"Your feed %q is %s.\n\nView it: %s/manage", title, reason, s.webURL,
		),
	)
	if err != nil && !errors.Is(err, connections.ErrNoMail) {
		s.logger.WarnContext(ctx, "feed notify: send failed",
			"feedID", feed.ID, "error", err)
		return
	}
	if s.push != nil {
		_, pushErr := s.push.Notify(ctx, feed.UserID, push.Notification{
			Title: fmt.Sprintf("Feed %q needs attention", title),
			Body:  fmt.Sprintf("Your feed %q is %s.", title, reason),
			URL:   s.webURL + "/manage",
			Tag:   "feed-problem-" + feed.ID.String(),
		})
		if pushErr != nil {
			s.logger.WarnContext(ctx, "feed notify: push failed",
				"feedID", feed.ID, "error", pushErr)
		}
	}
	if err = s.feeds.MarkNotified(ctx, feed.ID); err != nil {
		s.logger.WarnContext(ctx, "feed notify: mark-notified failed",
			"feedID", feed.ID, "error", err)
	}
}

func itemGUID(item *gofeed.Item) string {
	if item.ID != "" {
		return item.ID
	}
	return item.Link
}

// feedItemHTML returns the item's embedded full content. Feeds declaring the
// content namespace non-standardly carry it in the content:encoded extension.
func feedItemHTML(item *gofeed.Item) string {
	if item.Content != "" {
		return item.Content
	}
	return item.Extensions.Value("content", "encoded")
}

// probeMaxBytes caps the page fetched to confirm a suggested source exists.
const probeMaxBytes = int64(1 << 20)

// Probe fetches rawURL through the SSRF-safe client and returns where it
// landed, confirming a suggested source exists; a page over the cap exists
// too, at rawURL.
func (s *FeedService) Probe(ctx context.Context, rawURL string) (string, error) {
	res, err := s.webFetch.Get(ctx, rawURL, fetchOptions(probeMaxBytes, ""))
	if errors.Is(err, webfetch.ErrTooLarge) {
		return rawURL, nil
	}
	if err != nil {
		return "", err
	}
	return res.FinalURL, nil
}

// itemPtrs addresses a parsed feed's items without copying them.
func itemPtrs(items []gofeed.Item) []*gofeed.Item {
	out := make([]*gofeed.Item, len(items))
	for i := range items {
		out[i] = &items[i]
	}
	return out
}

// categoryTerms is the terms of a parsed item's categories.
func categoryTerms(cats []gofeed.Category) []string {
	out := make([]string, len(cats))
	for i, c := range cats {
		out[i] = c.Term
	}
	return out
}
