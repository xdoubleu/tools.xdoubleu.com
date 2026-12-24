package services

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/consumption"
)

// ErrNotConfigured is returned by TMDB-backed calls when no API key is set.
var ErrNotConfigured = errors.New("TMDB is not configured")

// moviesStore is the storage surface MovieService needs.
type moviesStore interface {
	entryStore
	seasonStore
	titleStore
	providerStore
}

// entryStore keeps a user's list of titles.
type entryStore interface {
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
	SetWatchedAt(
		ctx context.Context, userID string, entryID uuid.UUID, watchedAt []*time.Time,
	) error
	DeleteEntry(ctx context.Context, userID string, id uuid.UUID) error
	GetEntry(ctx context.Context, userID string, id uuid.UUID) (*domain.Entry, error)
	ListEntries(
		ctx context.Context, userID string, f domain.ListFilter,
	) ([]domain.Entry, bool, error)
	StatusesByKey(
		ctx context.Context, userID string, keys []domain.TitleKey,
	) (map[domain.TitleKey]string, error)
	EntryIDByKey(
		ctx context.Context, userID string, k domain.TitleKey,
	) (uuid.UUID, error)
	Stats(ctx context.Context, userID string) (*domain.Stats, error)
}

// seasonStore keeps seasons and what was watched.
type seasonStore interface {
	UpsertSeasons(ctx context.Context, titleID uuid.UUID, seasons []domain.Season) error
	ListSeasons(
		ctx context.Context, userID string, entryID uuid.UUID,
	) ([]domain.Season, error)
	SetSeasonWatchedAt(
		ctx context.Context,
		userID string,
		entryID uuid.UUID,
		number int,
		watchedAt []*time.Time,
	) error
	SeasonWatchSummaries(
		ctx context.Context, userID string,
	) (map[uuid.UUID]domain.SeasonWatchSummary, error)
}

// titleStore keeps titles shared between users.
type titleStore interface {
	UpsertTitle(ctx context.Context, t domain.Title) (uuid.UUID, error)
	DeleteOrphanTitles(ctx context.Context) (int64, error)
	DueTitles(ctx context.Context) ([]domain.TitleKey, error)
	SharedOwners(ctx context.Context) ([]string, error)
}

// providerStore keeps streaming providers.
type providerStore interface {
	ReplaceProviders(
		ctx context.Context, titleID uuid.UUID, providers []domain.Provider,
	) error
	ListProviders(ctx context.Context, titleID uuid.UUID) ([]domain.Provider, error)
	GetProviderIDs(ctx context.Context, userID string) ([]int64, error)
	SetProviderIDs(ctx context.Context, userID string, ids []int64) error
}

// familyStore resolves a user's family, creating a family-of-one on demand.
type familyStore interface {
	EnsureFamily(ctx context.Context, userID string) (uuid.UUID, error)
}

type MovieService struct {
	repo   moviesStore
	family familyStore
	tmdb   Catalog
	now    func() time.Time

	providers providerCache
}

// NewMovieService builds the service; tmdbClient is nil when no API key is
// configured and now is the clock aired seasons and new watches read.
func NewMovieService(
	store moviesStore,
	family familyStore,
	tmdbClient Catalog,
	now func() time.Time,
) *MovieService {
	//nolint:exhaustruct // the provider cache starts empty
	return &MovieService{repo: store, family: family, tmdb: tmdbClient, now: now}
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
	return s == domain.MediaTypeMovie || s == domain.MediaTypeSeries
}

func fromTMDB(t CatalogTitle) domain.Title {
	return domain.Title{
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
) ([]domain.SearchResult, error) {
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

	keys := make([]domain.TitleKey, len(titles))
	for i, t := range titles {
		keys[i] = domain.TitleKey{MediaType: t.MediaType, TMDBID: t.TMDBID}
	}
	statuses, err := s.repo.StatusesByKey(ctx, userID, keys)
	if err != nil {
		return nil, err
	}

	results := make([]domain.SearchResult, len(titles))
	for i, t := range titles {
		results[i] = domain.SearchResult{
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
) (*domain.Entry, error) {
	if !isMediaType(mediaType) {
		return nil, badRequest("media_type must be movie or series")
	}
	if status != domain.StatusWant && status != domain.StatusWatched {
		return nil, badRequest("status must be want or watched")
	}
	if s.tmdb == nil {
		return nil, ErrNotConfigured
	}

	t, err := s.fetch(ctx, domain.TitleKey{MediaType: mediaType, TMDBID: tmdbID})
	if errors.Is(err, ErrNotInCatalog) {
		return nil, database.ErrResourceNotFound
	}
	if err != nil {
		return nil, err
	}

	titleID, err := s.storeTitle(ctx, *t)
	if err != nil {
		return nil, err
	}
	id, err := s.repo.AddEntry(ctx, userID, titleID, status, unknownDate)
	if err != nil {
		return nil, err
	}
	entry, err := s.Get(ctx, userID, id)
	if err != nil || status != domain.StatusWatched {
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
) (*domain.Entry, bool, error) {
	if !isMediaType(mediaType) {
		return nil, false, badRequest("media_type must be movie or series")
	}
	id, err := s.repo.EntryIDByKey(
		ctx, userID, domain.TitleKey{MediaType: mediaType, TMDBID: tmdbID},
	)
	if err == nil {
		entry, getErr := s.Get(ctx, userID, id)
		return entry, false, getErr
	}
	if !errors.Is(err, database.ErrResourceNotFound) {
		return nil, false, err
	}
	entry, err := s.Add(ctx, userID, mediaType, tmdbID, domain.StatusWant, false)
	return entry, err == nil, err
}

func (s *MovieService) fetch(
	ctx context.Context,
	k domain.TitleKey,
) (*CatalogTitle, error) {
	if k.MediaType == domain.MediaTypeMovie {
		return s.tmdb.GetMovie(ctx, k.TMDBID)
	}
	return s.tmdb.GetSeries(ctx, k.TMDBID)
}

func (s *MovieService) storeTitle(
	ctx context.Context,
	t CatalogTitle,
) (uuid.UUID, error) {
	titleID, err := s.repo.UpsertTitle(ctx, fromTMDB(t))
	if err != nil {
		return titleID, err
	}
	providers := make([]domain.Provider, len(t.Providers))
	for i, p := range t.Providers {
		providers[i] = domain.Provider{
			ID:              p.ID,
			Name:            p.Name,
			LogoPath:        p.LogoPath,
			OfferType:       p.OfferType,
			DisplayPriority: p.DisplayPriority,
			Mine:            false,
		}
	}
	if err = s.repo.ReplaceProviders(ctx, titleID, providers); err != nil {
		return titleID, err
	}
	if len(t.Seasons) == 0 {
		return titleID, nil
	}
	seasons := make([]domain.Season, len(t.Seasons))
	for i, ts := range t.Seasons {
		//nolint:exhaustruct // catalog fields only; watches are per user
		seasons[i] = domain.Season{
			Number:       ts.Number,
			Name:         ts.Name,
			AirDate:      ts.AirDate,
			EpisodeCount: ts.EpisodeCount,
		}
	}
	return titleID, s.repo.UpsertSeasons(ctx, titleID, seasons)
}

// SetStatus changes the entry's status. Setting a series to watched ticks
// its aired seasons; unknownDate dates new watches unknown.
func (s *MovieService) SetStatus(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	status string,
	unknownDate bool,
) (*domain.Entry, error) {
	if !domain.IsStatus(status) {
		return nil, badRequest("unknown status")
	}
	if err := s.repo.SetStatus(ctx, userID, id, status, unknownDate); err != nil {
		return nil, err
	}
	entry, err := s.Get(ctx, userID, id)
	if err != nil || status != domain.StatusWatched {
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
) (*domain.Entry, error) {
	if !domain.IsRating(rating) {
		return nil, badRequest("rating must be 1 to 5")
	}
	if err := s.repo.SetRating(ctx, userID, id, rating); err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, id)
}

func (s *MovieService) Remove(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.repo.DeleteEntry(ctx, userID, id)
}

// Get returns the entry with its Belgian providers and, for a series, its
// seasons (flagged aired as of now), loading them from TMDB the first time
// they are missing.
func (s *MovieService) Get(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) (*domain.Entry, error) {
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
) (*domain.Entry, error) {
	entry, err := s.repo.GetEntry(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if !entry.Title.ProvidersFetched {
		s.backfillProviders(ctx, entry)
	}
	if err = s.loadProviders(ctx, userID, entry); err != nil {
		return nil, err
	}
	if entry.Title.MediaType != domain.MediaTypeSeries {
		return entry, nil
	}
	if entry.Seasons, err = s.repo.ListSeasons(ctx, userID, id); err != nil {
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
	f domain.ListFilter,
) ([]domain.Entry, bool, error) {
	if f.Offset < 0 {
		return nil, false, badRequest("offset must not be negative")
	}
	if f.Status != "" && !domain.IsStatus(f.Status) {
		return nil, false, badRequest("unknown status")
	}
	if f.MediaType != "" && !isMediaType(f.MediaType) {
		return nil, false, badRequest("media_type must be movie or series")
	}
	switch f.Sort {
	case "", domain.SortAdded, domain.SortTitle, domain.SortRelease,
		domain.SortRating:
	default:
		return nil, false, badRequest("sort must be added, title, release or rating")
	}
	return s.repo.ListEntries(ctx, userID, f)
}

func (s *MovieService) Stats(
	ctx context.Context,
	userID string,
) (*domain.Stats, error) {
	return s.repo.Stats(ctx, userID)
}

// SeasonWatchSummaries condenses each of the user's series' season watches,
// keyed by entry id.
func (s *MovieService) SeasonWatchSummaries(
	ctx context.Context,
	userID string,
) (map[uuid.UUID]domain.SeasonWatchSummary, error) {
	return s.repo.SeasonWatchSummaries(ctx, userID)
}

// backfillProviders fetches a title stored before providers were. A TMDB
// failure leaves them unfetched so the next read retries.
func (s *MovieService) backfillProviders(ctx context.Context, entry *domain.Entry) {
	if s.tmdb == nil {
		return
	}
	k := domain.TitleKey{MediaType: entry.Title.MediaType, TMDBID: entry.Title.TMDBID}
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
	entry *domain.Entry,
) error {
	providers, err := s.repo.ListProviders(ctx, entry.Title.ID)
	if err != nil {
		return err
	}
	mine, err := s.repo.GetProviderIDs(ctx, userID)
	if err != nil {
		return err
	}
	for i, p := range providers {
		providers[i].Mine = domain.StreamsOnMyServices(p.OfferType) &&
			slices.Contains(mine, p.ID)
	}
	entry.Providers = providers
	return nil
}
