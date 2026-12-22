package services

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/internal/consumption"
	"tools.xdoubleu.com/apps/movies/internal/models"
	"tools.xdoubleu.com/apps/movies/internal/repositories"
	"tools.xdoubleu.com/apps/movies/pkg/tmdb"
	"tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/kit/database"
)

// ErrNotConfigured is returned by TMDB-backed calls when no API key is set.
var ErrNotConfigured = errors.New("TMDB is not configured")

// titleCatalog stores the shared TMDB titles, their seasons and providers.
type titleCatalog interface {
	UpsertTitle(ctx context.Context, t models.Title) (uuid.UUID, error)
	UpsertSeasons(ctx context.Context, titleID uuid.UUID, seasons []models.Season) error
	ReplaceProviders(
		ctx context.Context, titleID uuid.UUID, providers []models.Provider,
	) error
	ListProviders(ctx context.Context, titleID uuid.UUID) ([]models.Provider, error)
	DeleteOrphanTitles(ctx context.Context) (int64, error)
	DueTitles(ctx context.Context) ([]models.TitleKey, error)
}

// backlogStore stores which titles are on each owner's list.
type backlogStore interface {
	AddEntry(
		ctx context.Context,
		userID string,
		titleID uuid.UUID,
		status string,
		unknownDate bool,
	) (uuid.UUID, error)
	SetStatus(
		ctx context.Context,
		userID string,
		id uuid.UUID,
		status string,
		unknownDate bool,
	) error
	SetRating(ctx context.Context, userID string, id uuid.UUID, rating *int) error
	DeleteEntry(ctx context.Context, userID string, id uuid.UUID) error
	GetEntry(ctx context.Context, userID string, id uuid.UUID) (*models.Entry, error)
	ListEntries(
		ctx context.Context, userID string, f models.ListFilter,
	) ([]models.Entry, bool, error)
	StatusesByKey(
		ctx context.Context, userID string, keys []models.TitleKey,
	) (map[models.TitleKey]string, error)
	EntryIDByKey(
		ctx context.Context, userID string, k models.TitleKey,
	) (uuid.UUID, error)
	SharedOwners(ctx context.Context) ([]string, error)
}

// watchHistory records an owner's watches and reports on them.
type watchHistory interface {
	ListSeasons(
		ctx context.Context, userID string, entryID uuid.UUID,
	) ([]models.Season, error)
	SetSeasonWatchedAt(
		ctx context.Context,
		userID string,
		entryID uuid.UUID,
		number int,
		watchedAt []*time.Time,
	) error
	SetWatchedAt(
		ctx context.Context, userID string, entryID uuid.UUID, watchedAt []*time.Time,
	) error
	SeasonWatchSummaries(
		ctx context.Context, userID string,
	) (map[uuid.UUID]models.SeasonWatchSummary, error)
	Stats(ctx context.Context, userID string) (*models.Stats, error)
}

// providerPrefs stores each owner's streaming services.
type providerPrefs interface {
	GetProviderIDs(ctx context.Context, userID string) ([]int64, error)
	SetProviderIDs(ctx context.Context, userID string, ids []int64) error
}

// familyStore resolves a user's family, creating a family-of-one on demand.
type familyStore interface {
	EnsureFamily(ctx context.Context, userID string) (uuid.UUID, error)
}

// MovieStores is the storage MovieService needs, one field per role.
type MovieStores struct {
	Titles    titleCatalog
	Backlog   backlogStore
	Watches   watchHistory
	Providers providerPrefs
}

var (
	_ titleCatalog  = (*repositories.MoviesRepository)(nil)
	_ backlogStore  = (*repositories.MoviesRepository)(nil)
	_ watchHistory  = (*repositories.MoviesRepository)(nil)
	_ providerPrefs = (*repositories.MoviesRepository)(nil)
)

type MovieService struct {
	titles  titleCatalog
	backlog backlogStore
	watches watchHistory
	prefs   providerPrefs
	family  familyStore
	tmdb    tmdb.Client
	now     func() time.Time

	providers providerCache
}

// NewMovieService builds the service; tmdbClient is nil when no API key is
// configured and now is the clock aired seasons and new watches read.
func NewMovieService(
	stores MovieStores,
	family familyStore,
	tmdbClient tmdb.Client,
	now func() time.Time,
) *MovieService {
	//nolint:exhaustruct // the provider cache starts empty
	return &MovieService{
		titles:  stores.Titles,
		backlog: stores.Backlog,
		watches: stores.Watches,
		prefs:   stores.Providers,
		family:  family,
		tmdb:    tmdbClient,
		now:     now,
	}
}

// Owner is the key the caller's list is stored under: their user ID, or the
// family's shared-list subject when shared.
func (s *MovieService) Owner(
	ctx context.Context,
	userID string,
	shared bool,
) (string, error) {
	if !shared {
		return userID, nil
	}
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return "", err
	}
	return consumption.SharedSubject(familyID), nil
}

func badRequest(msg string) error {
	return app.NewBadRequestError(msg)
}

func isMediaType(s string) bool {
	return s == tmdb.MediaTypeMovie || s == tmdb.MediaTypeSeries
}

func fromTMDB(t tmdb.Title) models.Title {
	return models.Title{
		ID:               uuid.Nil,
		MediaType:        t.MediaType,
		TMDBID:           t.TMDBID,
		Title:            t.Title,
		OriginalTitle:    t.OriginalTitle,
		ReleaseDate:      t.ReleaseDate,
		PosterPath:       t.PosterPath,
		Overview:         t.Overview,
		Genres:           t.Genres,
		Runtime:          t.Runtime,
		SeasonCount:      t.SeasonCount,
		WatchLink:        t.WatchLink,
		ProvidersFetched: true,
	}
}

func (s *MovieService) Search(
	ctx context.Context,
	userID string,
	query string,
) ([]models.SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	if s.tmdb == nil {
		return nil, ErrNotConfigured
	}

	titles, err := s.tmdb.Search(ctx, query)
	if err != nil {
		return nil, err
	}

	keys := make([]models.TitleKey, len(titles))
	for i, t := range titles {
		keys[i] = models.TitleKey{MediaType: t.MediaType, TMDBID: t.TMDBID}
	}
	statuses, err := s.backlog.StatusesByKey(ctx, userID, keys)
	if err != nil {
		return nil, err
	}

	results := make([]models.SearchResult, len(titles))
	for i, t := range titles {
		results[i] = models.SearchResult{
			Title: fromTMDB(t), Status: nil, VoteCount: t.VoteCount,
		}
		if status, ok := statuses[keys[i]]; ok {
			results[i].Status = &status
		}
	}
	return results, nil
}

// Add fetches the title's details from TMDB into the catalog and puts it in
// the user's backlog; re-adding only changes the status. A series added as
// watched ticks its aired seasons; unknownDate dates those watches unknown.
func (s *MovieService) Add(
	ctx context.Context,
	userID string,
	mediaType string,
	tmdbID int64,
	status string,
	unknownDate bool,
) (*models.Entry, error) {
	if !isMediaType(mediaType) {
		return nil, badRequest("media_type must be movie or series")
	}
	if status != models.StatusWant && status != models.StatusWatched {
		return nil, badRequest("status must be want or watched")
	}
	if s.tmdb == nil {
		return nil, ErrNotConfigured
	}

	t, err := s.fetch(ctx, models.TitleKey{MediaType: mediaType, TMDBID: tmdbID})
	if errors.Is(err, tmdb.ErrNotFound) {
		return nil, database.ErrResourceNotFound
	}
	if err != nil {
		return nil, err
	}

	titleID, err := s.storeTitle(ctx, *t)
	if err != nil {
		return nil, err
	}
	id, err := s.backlog.AddEntry(ctx, userID, titleID, status, unknownDate)
	if err != nil {
		return nil, err
	}
	entry, err := s.Get(ctx, userID, id)
	if err != nil || status != models.StatusWatched {
		return entry, err
	}
	return s.markSeriesWatched(ctx, userID, entry, unknownDate)
}

// Ensure returns the user's entry for a title, adding it as want when it is
// not in their backlog yet; created reports which. An existing entry is left
// untouched.
func (s *MovieService) Ensure(
	ctx context.Context,
	userID string,
	mediaType string,
	tmdbID int64,
) (*models.Entry, bool, error) {
	if !isMediaType(mediaType) {
		return nil, false, badRequest("media_type must be movie or series")
	}
	id, err := s.backlog.EntryIDByKey(
		ctx, userID, models.TitleKey{MediaType: mediaType, TMDBID: tmdbID},
	)
	if err == nil {
		entry, getErr := s.Get(ctx, userID, id)
		return entry, false, getErr
	}
	if !errors.Is(err, database.ErrResourceNotFound) {
		return nil, false, err
	}
	entry, err := s.Add(ctx, userID, mediaType, tmdbID, models.StatusWant, false)
	return entry, err == nil, err
}

func (s *MovieService) fetch(
	ctx context.Context,
	k models.TitleKey,
) (*tmdb.Title, error) {
	if k.MediaType == tmdb.MediaTypeMovie {
		return s.tmdb.GetMovie(ctx, k.TMDBID)
	}
	return s.tmdb.GetSeries(ctx, k.TMDBID)
}

func (s *MovieService) storeTitle(
	ctx context.Context,
	t tmdb.Title,
) (uuid.UUID, error) {
	titleID, err := s.titles.UpsertTitle(ctx, fromTMDB(t))
	if err != nil {
		return titleID, err
	}
	providers := make([]models.Provider, len(t.Providers))
	for i, p := range t.Providers {
		providers[i] = models.Provider{
			ID:              p.ID,
			Name:            p.Name,
			LogoPath:        p.LogoPath,
			OfferType:       p.OfferType,
			DisplayPriority: p.DisplayPriority,
			Mine:            false,
		}
	}
	if err = s.titles.ReplaceProviders(ctx, titleID, providers); err != nil {
		return titleID, err
	}
	if len(t.Seasons) == 0 {
		return titleID, nil
	}
	seasons := make([]models.Season, len(t.Seasons))
	for i, ts := range t.Seasons {
		//nolint:exhaustruct // catalog fields only; watches are per user
		seasons[i] = models.Season{
			Number:       ts.Number,
			Name:         ts.Name,
			AirDate:      ts.AirDate,
			EpisodeCount: ts.EpisodeCount,
		}
	}
	return titleID, s.titles.UpsertSeasons(ctx, titleID, seasons)
}

// SetStatus changes the entry's status. Setting a series to watched ticks
// its aired seasons; unknownDate dates new watches unknown.
func (s *MovieService) SetStatus(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	status string,
	unknownDate bool,
) (*models.Entry, error) {
	if !models.IsStatus(status) {
		return nil, badRequest("unknown status")
	}
	if err := s.backlog.SetStatus(ctx, userID, id, status, unknownDate); err != nil {
		return nil, err
	}
	entry, err := s.Get(ctx, userID, id)
	if err != nil || status != models.StatusWatched {
		return entry, err
	}
	return s.markSeriesWatched(ctx, userID, entry, unknownDate)
}

// SetRating rates the entry 1-5 stars; nil clears the rating.
func (s *MovieService) SetRating(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	rating *int,
) (*models.Entry, error) {
	if !models.IsRating(rating) {
		return nil, badRequest("rating must be 1 to 5")
	}
	if err := s.backlog.SetRating(ctx, userID, id, rating); err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, id)
}

func (s *MovieService) Remove(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.backlog.DeleteEntry(ctx, userID, id)
}

// Get returns the entry with its Belgian providers and, for a series, its
// seasons (flagged aired as of now), loading them from TMDB the first time
// they are missing.
func (s *MovieService) Get(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) (*models.Entry, error) {
	entry, err := s.load(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	now := s.now()
	for i := range entry.Seasons {
		entry.Seasons[i].HasAired = entry.Seasons[i].Aired(now)
	}
	return entry, nil
}

func (s *MovieService) load(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) (*models.Entry, error) {
	entry, err := s.backlog.GetEntry(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if !entry.Title.ProvidersFetched {
		s.backfillProviders(ctx, entry)
	}
	if err = s.loadProviders(ctx, userID, entry); err != nil {
		return nil, err
	}
	if entry.Title.MediaType != tmdb.MediaTypeSeries {
		return entry, nil
	}
	if entry.Seasons, err = s.watches.ListSeasons(ctx, userID, id); err != nil {
		return nil, err
	}
	if len(entry.Seasons) == 0 {
		return s.loadSeasons(ctx, userID, entry)
	}
	return entry, nil
}

func (s *MovieService) List(
	ctx context.Context,
	userID string,
	f models.ListFilter,
) ([]models.Entry, bool, error) {
	if f.Offset < 0 {
		return nil, false, badRequest("offset must not be negative")
	}
	if f.Status != "" && !models.IsStatus(f.Status) {
		return nil, false, badRequest("unknown status")
	}
	if f.MediaType != "" && !isMediaType(f.MediaType) {
		return nil, false, badRequest("media_type must be movie or series")
	}
	switch f.Sort {
	case "", models.SortAdded, models.SortTitle, models.SortRelease,
		models.SortRating:
	default:
		return nil, false, badRequest("sort must be added, title, release or rating")
	}
	return s.backlog.ListEntries(ctx, userID, f)
}

func (s *MovieService) Stats(
	ctx context.Context,
	userID string,
) (*models.Stats, error) {
	return s.watches.Stats(ctx, userID)
}

// SeasonWatchSummaries condenses each of the user's series' season watches,
// keyed by entry id.
func (s *MovieService) SeasonWatchSummaries(
	ctx context.Context,
	userID string,
) (map[uuid.UUID]models.SeasonWatchSummary, error) {
	return s.watches.SeasonWatchSummaries(ctx, userID)
}

// backfillProviders fetches a title stored before providers were. A TMDB
// failure leaves them unfetched so the next read retries.
func (s *MovieService) backfillProviders(ctx context.Context, entry *models.Entry) {
	if s.tmdb == nil {
		return
	}
	k := models.TitleKey{MediaType: entry.Title.MediaType, TMDBID: entry.Title.TMDBID}
	t, err := s.fetch(ctx, k)
	if err != nil {
		return
	}
	if _, err = s.storeTitle(ctx, *t); err == nil {
		entry.Title.WatchLink = t.WatchLink
	}
}

// loadProviders fills the entry's providers, marking the ones on the user's
// services.
func (s *MovieService) loadProviders(
	ctx context.Context,
	userID string,
	entry *models.Entry,
) error {
	providers, err := s.titles.ListProviders(ctx, entry.Title.ID)
	if err != nil {
		return err
	}
	mine, err := s.prefs.GetProviderIDs(ctx, userID)
	if err != nil {
		return err
	}
	for i, p := range providers {
		providers[i].Mine = models.StreamsOnMyServices(p.OfferType) &&
			slices.Contains(mine, p.ID)
	}
	entry.Providers = providers
	return nil
}
