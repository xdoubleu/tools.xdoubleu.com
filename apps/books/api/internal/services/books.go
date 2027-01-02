package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"

	"tools.xdoubleu.com/apps/books/api/internal/authorname"
	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/goodreads"
	"tools.xdoubleu.com/apps/books/api/internal/services/positions"
	"tools.xdoubleu.com/apps/books/api/internal/services/storage"
	"tools.xdoubleu.com/common/api/kit/database"
)

// ErrExternalNotFound is returned when the provider is unavailable or has no match.
var ErrExternalNotFound = errors.New("external book not found")

// ErrDerivedTag is returned when a caller tries to change a tag only the
// Kobo store sync sets.
var ErrDerivedTag = errors.New("tag is set automatically and can't be changed")

// ErrInvalidShelf wraps a rejected shelf name.
var ErrInvalidShelf = errors.New("invalid shelf")

// ErrEmptyTag is returned for a blank tag name.
var ErrEmptyTag = errors.New("tag name cannot be empty")

// ErrInvalidReadingSource wraps an unknown reading-progress source.
var ErrInvalidReadingSource = errors.New("invalid reading source")

const externalSearchMaxCandidates = 10

// Source names; "manual" marks hand-entered books with no provenance.
const (
	sourceHardcover = "hardcover"
	sourceUniCat    = "unicat"
	sourceManual    = "manual"
)

type BookService struct {
	logger       *slog.Logger
	books        BookStore
	seriesStore  SeriesStore
	bookFiles    BookFileStore
	objectStore  storage.ObjectStore
	readingState ReadingStateStore
	uniCat       UniCatClient
	hardcover    HardcoverClient
	resyncSource ResyncSource
	coverFetcher CoverFetcher
	coverWarms   singleflight.Group
	seriesCache  *seriesCache
	// seriesBackfill is nil in tests that build a BookService directly.
	seriesBackfill SeriesBackfillStore
	// physical follows digital positions on a physical copy; nil in tests
	// that build a BookService directly.
	physical *positions.PhysicalService
}

// SearchLibrary searches the user's own library by title/author substring.
func (s *BookService) SearchLibrary(
	ctx context.Context,
	userID string,
	query string,
	limit int32,
	offset int32,
) ([]domain.UserBook, bool, error) {
	return s.books.SearchLibrary(ctx, userID, query, limit, offset)
}

// HasISBN13 reports whether userID's library holds a book with isbn13.
func (s *BookService) HasISBN13(
	ctx context.Context,
	userID string,
	isbn13 string,
) (bool, error) {
	_, err := s.books.FindUserBookByISBN13(ctx, userID, isbn13)
	if errors.Is(err, database.ErrResourceNotFound) {
		return false, nil
	}
	return err == nil, err
}

// SearchExternal fans out to every configured provider and keeps each source's
// matches side by side. Interactive callers should narrow with
// FilterExternalByQuery; tryExternalLookup wants the providers' raw top hit.
func (s *BookService) SearchExternal(
	ctx context.Context,
	query string,
) []SourceProposal {
	if query == "" {
		return nil
	}
	proposals, _ := s.searchProviders(
		ctx, s.logger, query, buildSearchQueries(query, nil), nil,
		topCandidates(externalSearchMaxCandidates), nil,
	)
	return proposals
}

// FilterExternalByQuery keeps proposals whose title+authors contain every
// normalised query word (providers only search title). Unfiltered when query
// has no tokens.
func FilterExternalByQuery(query string, proposals []SourceProposal) []SourceProposal {
	tokens := titleTokens(query)
	if len(tokens) == 0 {
		return proposals
	}

	out := make([]SourceProposal, 0, len(proposals))
	for _, p := range proposals {
		haystack := normalizeString(p.Title + " " + strings.Join(p.Authors, " "))
		if containsAllTokens(haystack, tokens) {
			out = append(out, p)
		}
	}
	return out
}

func containsAllTokens(haystack string, tokens []string) bool {
	for _, t := range tokens {
		if !strings.Contains(haystack, t) {
			return false
		}
	}
	return true
}

// GetExternal fetches one book from a provider by ISBN13 (the provider-scoped
// ID), returning ErrExternalNotFound when unavailable or unmatched.
func (s *BookService) GetExternal(
	ctx context.Context,
	provider string,
	providerID string,
) (*SourceProposal, error) {
	switch provider {
	case sourceHardcover:
		if s.hardcover == nil {
			return nil, ErrExternalNotFound
		}
		d, err := s.hardcover.GetByISBN(ctx, providerID)
		if err != nil {
			if errors.Is(err, ErrNoHardcoverBook) {
				return nil, ErrExternalNotFound
			}
			return nil, err
		}
		p := newSourceProposalFromCandidate(sourceHardcover, hcCandidate(*d))
		return &p, nil
	case sourceUniCat:
		if s.uniCat == nil {
			return nil, ErrExternalNotFound
		}
		d, err := s.uniCat.GetByISBN(ctx, providerID)
		if err != nil {
			if errors.Is(err, ErrNoUniCatBook) {
				return nil, ErrExternalNotFound
			}
			return nil, err
		}
		p := newSourceProposalFromCandidate(
			sourceUniCat,
			titleOnlyCandidate{ //nolint:exhaustruct // UniCat has no cover images
				title: d.Title, authors: d.Authors, isbn13: d.ISBN13,
				description: d.Description, pageCount: d.PageCount,
			},
		)
		return &p, nil
	default:
		return nil, ErrExternalNotFound
	}
}

// SetBookISBN sets a catalog book's isbn13, returning ErrResourceConflict when
// another row already holds it.
func (s *BookService) SetBookISBN(
	ctx context.Context,
	bookID uuid.UUID,
	isbn13 string,
) error {
	// Normalize so hyphenated input hits the same unique index entry.
	isbn13 = normalizeISBN(isbn13)

	book, err := s.books.GetBookByID(ctx, bookID)
	if err != nil {
		return err
	}

	if conflictErr := s.checkISBNConflict(ctx, bookID, isbn13); conflictErr != nil {
		return conflictErr
	}

	book.ISBN13 = &isbn13
	return s.books.UpdateBookByID(ctx, *book)
}

func (s *BookService) checkISBNConflict(
	ctx context.Context,
	bookID uuid.UUID,
	isbn13 string,
) error {
	existing, err := s.books.GetCatalogBookByISBN13(ctx, isbn13)
	if err != nil && !errors.Is(err, database.ErrResourceNotFound) {
		return err
	}
	if existing != nil && existing.ID != bookID {
		return database.ErrResourceConflict
	}
	return nil
}

// UpdateBook overwrites a catalog book's metadata and syncs the cover cache to
// rawCoverURL (cleared when empty). Returns ErrResourceConflict on a taken ISBN.
func (s *BookService) UpdateBook(
	ctx context.Context,
	bookID uuid.UUID,
	metadata domain.Book,
	rawCoverURL string,
) (*domain.Book, error) {
	existing, getErr := s.books.GetBookByID(ctx, bookID)
	if getErr != nil {
		return nil, getErr
	}
	// The cached total belongs to the series, not the edit form.
	if metadata.Series != nil && existing.Series != nil &&
		metadata.Series.Name == existing.Series.Name && metadata.Series.Total == nil {
		metadata.Series.Total = existing.Series.Total
	}

	if metadata.ISBN13 != nil {
		if err := s.checkISBNConflict(ctx, bookID, *metadata.ISBN13); err != nil {
			return nil, err
		}
	}

	metadata.ID = bookID
	if err := s.books.UpdateBookByID(ctx, metadata); err != nil {
		return nil, err
	}

	if rawCoverURL != "" {
		if cacheErr := s.cacheCoverFromURL(ctx, bookID, rawCoverURL); cacheErr != nil {
			s.logger.Warn("failed to cache book cover",
				"bookID", bookID, "err", cacheErr)
		}
	} else if clearErr := s.clearCoverCache(ctx, bookID); clearErr != nil {
		s.logger.Warn("failed to clear book cover cache",
			"bookID", bookID, "err", clearErr)
	}

	return s.books.GetBookByID(ctx, bookID)
}

func (s *BookService) AddToLibrary(
	ctx context.Context,
	userID string,
	ext SourceProposal,
	status string,
	initialTags []string,
) (*domain.UserBook, error) {
	bookID, err := s.upsertCatalogBook(ctx, ext)
	if err != nil {
		return nil, err
	}
	return s.addUserBook(ctx, userID, bookID, status, initialTags)
}

// AddToLibraryIfAbsent is AddToLibrary, except a book userID already owns is
// returned untouched rather than moved to status.
func (s *BookService) AddToLibraryIfAbsent(
	ctx context.Context,
	userID string,
	ext SourceProposal,
	status string,
) (*domain.UserBook, error) {
	bookID, err := s.upsertCatalogBook(ctx, ext)
	if err != nil {
		return nil, err
	}
	existing, err := s.books.GetUserBook(ctx, userID, bookID)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, database.ErrResourceNotFound) {
		return nil, err
	}
	return s.addUserBook(ctx, userID, bookID, status, []string{})
}

func (s *BookService) upsertCatalogBook(
	ctx context.Context,
	ext SourceProposal,
) (uuid.UUID, error) {
	book := externalToBook(s.enrichByISBN(ctx, ext))
	saved, err := s.books.UpsertBook(ctx, book)
	if err != nil {
		return uuid.Nil, err
	}

	// Eager-fetch into R2 so the cover proxy never needs a live fetch; only
	// when this call's URL is the one the catalog kept.
	if book.CoverURL != nil && *book.CoverURL != "" &&
		saved.CoverURL != nil && *saved.CoverURL == *book.CoverURL {
		if cacheErr := s.cacheCoverFromURL(
			ctx,
			saved.ID,
			*book.CoverURL,
		); cacheErr != nil {
			s.logger.WarnContext(ctx, "failed to cache book cover",
				"bookID", saved.ID, "error", cacheErr)
		}
	}
	return saved.ID, nil
}

func (s *BookService) addUserBook(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	status string,
	initialTags []string,
) (*domain.UserBook, error) {
	ub := domain.UserBook{ //nolint:exhaustruct //optional fields
		UserID:         userID,
		BookID:         bookID,
		Status:         status,
		Tags:           initialTags,
		ShelfPositions: map[string]int{},
	}
	if err := s.books.UpsertUserBook(ctx, ub); err != nil {
		return nil, err
	}
	if err := s.registerCustomShelf(ctx, userID, status); err != nil {
		return nil, err
	}

	return s.books.GetUserBook(ctx, userID, bookID)
}

func (s *BookService) UpdateStatus(
	ctx context.Context,
	userID string,
	ub domain.UserBook,
) error {
	if err := s.books.UpsertUserBook(ctx, ub); err != nil {
		return err
	}
	return s.registerCustomShelf(ctx, userID, ub.Status)
}

// registerCustomShelf records a custom status so the shelf persists after its
// last book leaves. Built-in statuses are never stored.
func (s *BookService) registerCustomShelf(
	ctx context.Context,
	userID, status string,
) error {
	if builtInStatuses[status] {
		return nil
	}
	return s.books.EnsureShelf(ctx, userID, status)
}

// UpdateFinishedAt overwrites the read-date history for a user's book.
func (s *BookService) UpdateFinishedAt(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	finishedAt []time.Time,
) error {
	return s.books.UpdateFinishedAt(ctx, userID, bookID, finishedAt)
}

// ToggleTag adds the tag when absent, else removes it.
func (s *BookService) ToggleTag(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	tag string,
) error {
	if tag == domain.TagOwnBol {
		return ErrDerivedTag
	}
	ub, err := s.books.GetUserBook(ctx, userID, bookID)
	if err != nil {
		return err
	}
	return s.setTag(ctx, userID, ub, tag, !slices.Contains(ub.Tags, tag))
}

// SetTag adds (enabled) or removes a tag; a repeat changes nothing.
func (s *BookService) SetTag(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	tag string,
	enabled bool,
) error {
	if tag == domain.TagOwnBol {
		return ErrDerivedTag
	}
	ub, err := s.books.GetUserBook(ctx, userID, bookID)
	if err != nil {
		return err
	}
	return s.setTag(ctx, userID, ub, tag, enabled)
}

func (s *BookService) setTag(
	ctx context.Context,
	userID string,
	ub *domain.UserBook,
	tag string,
	enabled bool,
) error {
	newTags := slices.DeleteFunc(slices.Clone(ub.Tags), func(t string) bool {
		return t == tag
	})
	if enabled {
		newTags = append(newTags, tag)
	}

	koboSyncEnabled := slices.Contains(newTags, domain.TagKoboSync)
	if err := s.books.UpdateTags(
		ctx, userID, ub.BookID, newTags, koboSyncEnabled,
	); err != nil {
		return err
	}

	if tag != domain.TagKoboSync {
		return nil
	}
	// Disabling leaves the copy on the device, so tombstone it; re-enabling clears
	// a stale tombstone.
	if koboSyncEnabled {
		return s.books.DeleteKoboRemoval(ctx, userID, ub.BookID)
	}
	return s.books.UpsertKoboRemoval(ctx, userID, ub.BookID)
}

func (s *BookService) GetUserBook(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) (*domain.UserBook, error) {
	return s.books.GetUserBook(ctx, userID, bookID)
}

// builtInStatuses carry semantics (progress gating, rating unlock), so shelf
// RPCs can't rename or delete them.
//
//nolint:gochecknoglobals // effectively a constant set
var builtInStatuses = map[string]bool{
	domain.StatusToRead:  true,
	domain.StatusReading: true,
	domain.StatusRead:    true,
	domain.StatusDropped: true,
}

// ListShelves returns every registered custom shelf, including empty ones.
func (s *BookService) ListShelves(
	ctx context.Context,
	userID string,
) ([]string, error) {
	return s.books.ListShelves(ctx, userID)
}

// CreateShelf registers a new empty custom shelf.
func (s *BookService) CreateShelf(
	ctx context.Context,
	userID string,
	name string,
) error {
	if name == "" {
		return fmt.Errorf("%w: name cannot be empty", ErrInvalidShelf)
	}
	if builtInStatuses[name] {
		return fmt.Errorf("%w: cannot create built-in shelf %q", ErrInvalidShelf, name)
	}
	return s.books.EnsureShelf(ctx, userID, name)
}

// RenameShelf renames a custom shelf (= status) across the user's library.
func (s *BookService) RenameShelf(
	ctx context.Context,
	userID string,
	oldName string,
	newName string,
) (uint32, error) {
	if builtInStatuses[oldName] {
		return 0, fmt.Errorf(
			"%w: cannot rename built-in shelf %q",
			ErrInvalidShelf,
			oldName,
		)
	}
	if builtInStatuses[newName] {
		return 0, fmt.Errorf(
			"%w: cannot rename shelf to built-in value %q", ErrInvalidShelf, newName,
		)
	}
	if newName == "" {
		return 0, fmt.Errorf("%w: name cannot be empty", ErrInvalidShelf)
	}
	return s.books.RenameShelf(ctx, userID, oldName, newName)
}

// DeleteShelf moves every book on a custom shelf to targetName, which may be
// a built-in status.
func (s *BookService) DeleteShelf(
	ctx context.Context,
	userID string,
	name string,
	targetName string,
) (uint32, error) {
	if builtInStatuses[name] {
		return 0, fmt.Errorf(
			"%w: cannot delete built-in shelf %q",
			ErrInvalidShelf,
			name,
		)
	}
	if targetName == "" {
		return 0, fmt.Errorf("%w: target name cannot be empty", ErrInvalidShelf)
	}
	return s.books.DeleteShelf(ctx, userID, name, targetName)
}

// RenameTag renames a tag across the user's library.
func (s *BookService) RenameTag(
	ctx context.Context,
	userID string,
	oldName string,
	newName string,
) (uint32, error) {
	if oldName == "" || newName == "" {
		return 0, ErrEmptyTag
	}
	if oldName == domain.TagOwnBol || newName == domain.TagOwnBol {
		return 0, ErrDerivedTag
	}
	return s.books.RenameTag(ctx, userID, oldName, newName)
}

// DeleteTag removes a tag from every book in the user's library.
func (s *BookService) DeleteTag(
	ctx context.Context,
	userID string,
	name string,
) (uint32, error) {
	if name == "" {
		return 0, ErrEmptyTag
	}
	if name == domain.TagOwnBol {
		return 0, ErrDerivedTag
	}
	return s.books.DeleteTag(ctx, userID, name)
}

func (s *BookService) GetByStatus(
	ctx context.Context,
	userID string,
	status string,
) ([]domain.UserBook, error) {
	return s.books.GetByStatus(ctx, userID, status)
}

func (s *BookService) GetLibrary(
	ctx context.Context,
	userID string,
) ([]domain.UserBook, error) {
	return s.books.GetLibrary(ctx, userID)
}

// ImportFromCSV upserts a Goodreads CSV export and returns the imported count.
func (s *BookService) ImportFromCSV(
	ctx context.Context,
	userID string,
	r io.Reader,
) (int, error) {
	entries, err := goodreads.ParseCSV(r)
	if err != nil {
		return 0, err
	}

	bookList := make([]domain.Book, len(entries))
	ubList := make([]domain.UserBook, len(entries))
	for i, e := range entries {
		bookList[i] = e.Book
		bookList[i].Authors = authorname.NormalizeAll(e.Book.Authors)
		title, hint := splitSeriesTitle(e.Book.Title)
		bookList[i].Title = title
		if bookList[i].Series == nil {
			bookList[i].Series = hint
		}
		ubList[i] = e.UserBook
		ubList[i].UserID = userID
	}

	s.logger.DebugContext(ctx, fmt.Sprintf("importing %d books from CSV", len(entries)))

	if err = s.books.BatchUpsert(ctx, userID, bookList, ubList); err != nil {
		return 0, err
	}

	return len(entries), nil
}

// BuildReadProgress returns sorted cumulative labels+values for the progress chart.
func (s *BookService) BuildReadProgress(
	ctx context.Context,
	userID string,
) ([]string, []string, error) {
	dates, err := s.books.GetFinishedDates(ctx, userID)
	if err != nil {
		return nil, nil, err
	}

	uniqueDates := []string{}
	for _, d := range dates {
		ds := d.Format(domain.ProgressDateFormat)
		if !slices.Contains(uniqueDates, ds) {
			uniqueDates = append(uniqueDates, ds)
		}
	}
	slices.Sort(uniqueDates)

	labels := make([]string, 0, len(uniqueDates))
	values := make([]string, 0, len(uniqueDates))
	cumulative := 0
	for _, ds := range uniqueDates {
		count := countDatesOn(dates, ds)
		cumulative += count
		labels = append(labels, ds)
		values = append(values, fmt.Sprintf("%d", cumulative))
	}

	return labels, values, nil
}

func countDatesOn(dates []time.Time, dateStr string) int {
	count := 0
	for _, d := range dates {
		if d.Format(domain.ProgressDateFormat) == dateStr {
			count++
		}
	}
	return count
}

// enrichByISBN best-effort fills missing fields on a search result via the
// other providers' ISBN lookup, which can be more complete than search
// (UniCat especially). Failures never block an add.
func (s *BookService) enrichByISBN(
	ctx context.Context,
	ext SourceProposal,
) SourceProposal {
	if ext.ISBN13 == "" {
		return ext
	}
	if ext.Description != "" && ext.PageCount != 0 && ext.CoverURL != "" {
		return ext
	}

	if s.hardcover != nil {
		detail, err := s.hardcover.GetByISBN(ctx, ext.ISBN13)
		if err != nil && !errors.Is(err, ErrNoHardcoverBook) {
			s.logger.WarnContext(ctx, "hardcover ISBN lookup failed", "error", err)
		}
		if detail != nil {
			ext.Description = fillStrIfEmpty(ext.Description, detail.Description)
			ext.PageCount = fillIntIfZero(ext.PageCount, detail.PageCount)
			ext.CoverURL = fillStrIfEmpty(ext.CoverURL, detail.CoverURL)
			if ext.SeriesName == "" {
				ext.setSeries(hcSeries(detail.Series))
				ext.setSeriesAlts(detail.SeriesAlts)
			}
		}
	}

	if s.uniCat != nil && (ext.Description == "" || ext.PageCount == 0) {
		detail, err := s.uniCat.GetByISBN(ctx, ext.ISBN13)
		if err != nil && !errors.Is(err, ErrNoUniCatBook) {
			s.logger.WarnContext(ctx, "unicat ISBN lookup failed", "error", err)
		}
		if detail != nil {
			ext.Description = fillStrIfEmpty(ext.Description, detail.Description)
			ext.PageCount = fillIntIfZero(ext.PageCount, detail.PageCount)
		}
	}

	return ext
}

func fillStrIfEmpty(cur string, src *string) string {
	if cur == "" && src != nil {
		return *src
	}
	return cur
}

func fillIntIfZero(cur int, src *int) int {
	if cur == 0 && src != nil {
		return *src
	}
	return cur
}

func externalToBook(ext SourceProposal) domain.Book {
	title, hint := splitSeriesTitle(ext.Title)
	var coverURL *string
	if ext.CoverURL != "" {
		coverURL = &ext.CoverURL
	}
	var isbn13 *string
	if ext.ISBN13 != "" {
		isbn13 = &ext.ISBN13
	}
	var description *string
	if ext.Description != "" {
		description = &ext.Description
	}
	var pageCount *int
	if ext.PageCount != 0 {
		pageCount = &ext.PageCount
	}

	// Hand-entered books (Source "manual"/"") keep a NULL metadata source.
	var metadataSource *string
	if ext.Source != "" && ext.Source != sourceManual {
		source := ext.Source
		metadataSource = &source
	}

	series := chooseSeries(ext, hint)
	if series != nil && series.PositionEnd == nil {
		series.PositionEnd = detectCoveredEnd(series, ext.Title, ext.Description)
	}

	return domain.Book{ //nolint:exhaustruct //optional fields
		Title:          title,
		Authors:        authorname.NormalizeAll(ext.Authors),
		ISBN13:         isbn13,
		CoverURL:       coverURL,
		Description:    description,
		PageCount:      pageCount,
		MetadataSource: metadataSource,
		Series:         series,
	}
}

// ListKoboSyncBooks returns the user's kobo-sync books that have a ready KEPUB.
func (s *BookService) ListKoboSyncBooks(
	ctx context.Context,
	userID string,
) ([]domain.KoboSyncBook, error) {
	return s.books.ListKoboSyncBooks(ctx, userID)
}

// UpdateKoboLastSynced records the converter version and CoverImageId last
// sent to the device, so the next sync can detect a regenerated file or a
// new cover id.
func (s *BookService) UpdateKoboLastSynced(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	converterVersion int16,
	coverImageID string,
) error {
	return s.books.UpdateKoboLastSynced(
		ctx, userID, bookID, converterVersion, coverImageID)
}

// ListKoboRemovals returns books tombstoned for removal from the user's Kobo.
func (s *BookService) ListKoboRemovals(
	ctx context.Context,
	userID string,
) ([]domain.KoboRemoval, error) {
	return s.books.ListKoboRemovals(ctx, userID)
}

// GetKoboSyncBook returns one kobo-sync book with a ready file, or
// ErrResourceNotFound.
func (s *BookService) GetKoboSyncBook(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) (domain.KoboSyncBook, error) {
	return s.books.GetKoboSyncBook(ctx, userID, bookID)
}

// UpdateReadingProgress stores a resumable reading position (source
// web/kobo/manual; percent clamped to 0-100). A write read earlier than the
// stored one is a no-op.
func (s *BookService) UpdateReadingProgress(
	ctx context.Context,
	state domain.BookReadingState,
) error {
	_, err := s.upsertReadingProgress(ctx, state)
	return err
}

// upsertReadingProgress returns the stored updated_at, nil when the write was
// dropped. The most recently read position wins (see UpsertIfNewer). A write
// with no progress — a 0% or, for a Kobo, location-less update — never lowers
// the stored percent: those come from opens and re-downloads, not reading.
func (s *BookService) upsertReadingProgress(
	ctx context.Context,
	state domain.BookReadingState,
) (*time.Time, error) {
	if state.Source != domain.ReadingSourceWeb &&
		state.Source != domain.ReadingSourceKobo &&
		state.Source != domain.ReadingSourceManual {
		return nil, fmt.Errorf("%w %q", ErrInvalidReadingSource, state.Source)
	}
	state.Percent = max(0, min(state.Percent, domain.MaxProgressPercent))

	// A 0% write (any source) is an open-time settle or re-open, never a real
	// read; it must not clobber a stored position. Any error here
	// (including "no existing state") just means there's nothing to regress
	// against — fall through to the upsert below.
	if state.Percent == 0 {
		existing, err := s.readingState.Get(ctx, state.UserID, state.BookID)
		if err == nil && existing.Percent > 0 {
			return nil, nil //nolint:nilnil // nil time means the write was dropped
		}
	}

	// A Kobo update without a location, at a lower percent, is a stale
	// re-report too.
	if state.Source == domain.ReadingSourceKobo && state.Location == nil {
		existing, err := s.readingState.Get(ctx, state.UserID, state.BookID)
		if err == nil && state.Percent < existing.Percent {
			return nil, nil //nolint:nilnil // nil time means the write was dropped
		}
	}

	updatedAt, err := s.readingState.UpsertIfNewer(ctx, state)
	if err != nil || updatedAt == nil {
		return nil, err
	}
	if s.physical != nil {
		s.physical.FollowDigital(ctx, state, *updatedAt)
	}

	// Non-zero progress promotes to-read/dropped to currently-reading.
	if state.Percent > 0 {
		err = s.books.UpdateLibraryProgress(
			ctx, state.UserID, state.BookID, state.Percent,
		)
	}
	return updatedAt, err
}

// GetReadingState returns the current resumable position for a book.
func (s *BookService) GetReadingState(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) (*domain.BookReadingState, error) {
	return s.readingState.Get(ctx, userID, bookID)
}

// SetContentHTML stores a book's readability-extracted article body.
func (s *BookService) SetContentHTML(
	ctx context.Context,
	bookID uuid.UUID,
	html string,
) error {
	return s.books.SetBookContentHTML(ctx, bookID, html)
}

// SetAddedAt overwrites a user's library-add timestamp for a book.
func (s *BookService) SetAddedAt(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	addedAt time.Time,
) error {
	return s.books.UpdateUserBookAddedAt(ctx, userID, bookID, addedAt)
}

// GetContentHTML returns the stored article HTML, or "" if none.
func (s *BookService) GetContentHTML(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) (string, error) {
	html, err := s.books.GetBookContentHTML(ctx, userID, bookID)
	if err != nil {
		return "", err
	}
	if html == nil {
		return "", nil
	}
	return *html, nil
}

// ListReadingStates returns all the user's reading states by book ID, avoiding
// N+1 GetReadingState calls.
func (s *BookService) ListReadingStates(
	ctx context.Context,
	userID string,
) (map[uuid.UUID]*domain.BookReadingState, error) {
	rows, err := s.readingState.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	index := make(map[uuid.UUID]*domain.BookReadingState, len(rows))
	for i := range rows {
		index[rows[i].BookID] = &rows[i]
	}
	return index, nil
}

// UpdateProgress persists progress: pages mode tracks current_page, percent
// mode tracks progress_percent (clamped 0-100).
func (s *BookService) UpdateProgress(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	mode string,
	currentPage int,
	progressPercent int,
) error {
	if mode != domain.ProgressModePages && mode != domain.ProgressModePercent {
		return fmt.Errorf("invalid progress mode %q", mode)
	}
	if currentPage < 0 {
		currentPage = 0
	}
	if progressPercent < 0 {
		progressPercent = 0
	}
	if progressPercent > domain.MaxProgressPercent {
		progressPercent = domain.MaxProgressPercent
	}

	return s.books.UpdateProgress(
		ctx, userID, bookID, mode, currentPage, progressPercent,
	)
}

// tombstoneIfKoboSynced tombstones a kobo-synced book. Must run before the
// delete, or the device copy can never be un-synced.
func (s *BookService) tombstoneIfKoboSynced(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) error {
	ub, err := s.books.GetUserBook(ctx, userID, bookID)
	if err != nil {
		if errors.Is(err, database.ErrResourceNotFound) {
			return nil
		}
		return err
	}
	if !slices.Contains(ub.Tags, domain.TagKoboSync) {
		return nil
	}
	return s.books.UpsertKoboRemoval(ctx, userID, bookID)
}

// RemoveFromLibrary removes a book and the caller's files and reading state;
// the catalog row and its R2 objects go too once no library references it.
// R2 deletes are best-effort; the daily storage scan sweeps leftovers.
//
//nolint:gocognit // linear cleanup sequence
func (s *BookService) RemoveFromLibrary(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) error {
	if err := s.tombstoneIfKoboSynced(ctx, userID, bookID); err != nil {
		return err
	}

	files, err := s.bookFiles.ListByBook(ctx, userID, bookID)
	if err != nil {
		return err
	}

	if _, err = s.bookFiles.DeleteByUserBook(ctx, userID, bookID); err != nil {
		return err
	}

	for _, f := range files {
		if f.StorageKey == "" {
			continue
		}
		remaining, countErr := s.bookFiles.CountByStorageKey(ctx, f.StorageKey)
		if countErr != nil {
			s.logger.Warn("failed to count references for book file",
				"key", f.StorageKey, "err", countErr)
			continue
		}
		if remaining > 0 {
			continue
		}
		delErr := storage.DeleteWithRetry(ctx, s.objectStore, f.StorageKey)
		if delErr != nil {
			s.logger.Error("failed to delete book file from object store",
				"key", f.StorageKey, "err", delErr)
		}
	}

	if err = s.readingState.DeleteByBook(ctx, userID, bookID); err != nil {
		return err
	}

	if err = s.books.DeleteUserBook(ctx, userID, bookID); err != nil {
		return err
	}

	deleted, err := s.books.DeleteOrphanedBook(ctx, bookID)
	if err != nil {
		return err
	}
	if deleted {
		for _, key := range []string{bookCoverKey(bookID), bookCoverMissingKey(bookID)} {
			if delErr := storage.DeleteWithRetry(
				ctx,
				s.objectStore,
				key,
			); delErr != nil {
				s.logger.Error("failed to delete book cover from object store",
					"key", key, "err", delErr)
			}
		}
	}

	return nil
}

// ListCatalogBooks returns all catalog books ordered by title.
func (s *BookService) ListCatalogBooks(
	ctx context.Context,
) ([]domain.Book, error) {
	return s.books.ListCatalogBooks(ctx)
}

// FindDuplicates groups likely-duplicate books across the whole catalog, with
// the caller's user_book data overlaid.
func (s *BookService) FindDuplicates(
	ctx context.Context,
	userID string,
) ([]DuplicateGroup, error) {
	lib, err := s.books.GetCatalogWithUserOverlay(ctx, userID)
	if err != nil {
		return nil, err
	}
	return FindDuplicateGroups(lib), nil
}

// consolidateUserBookData merges loserBookIDs into the winner for one user,
// creating a winner row if needed and skipping unowned losers. Returns the
// storage keys of deleted duplicate files for global R2 cleanup.
//
//nolint:cyclop,funlen,gocognit,gocyclo // per-user merge; cannot split further
func (s *BookService) consolidateUserBookData(
	ctx context.Context,
	userID string,
	winnerBookID uuid.UUID,
	loserBookIDs []uuid.UUID,
	statusOverride *string,
) ([]string, error) {
	winner, err := s.books.GetUserBook(ctx, userID, winnerBookID)
	winnerOwned := true
	if err != nil {
		if !errors.Is(err, database.ErrResourceNotFound) {
			return nil, fmt.Errorf("load winner for user %s: %w", userID, err)
		}
		winnerOwned = false
		winner = &domain.UserBook{ //nolint:exhaustruct // zero-value seed for unowned winner
			UserID:         userID,
			BookID:         winnerBookID,
			Tags:           []string{},
			FinishedAt:     []time.Time{},
			ShelfPositions: make(map[string]int),
		}
	}

	var ownedLosers []uuid.UUID
	for _, loserID := range loserBookIDs {
		loser, loserErr := s.books.GetUserBook(ctx, userID, loserID)
		if errors.Is(loserErr, database.ErrResourceNotFound) {
			continue // user doesn't own this loser — skip
		}
		if loserErr != nil {
			return nil, fmt.Errorf(
				"load loser %s for user %s: %w", loserID, userID, loserErr,
			)
		}
		ownedLosers = append(ownedLosers, loserID)

		for _, tag := range loser.Tags {
			if !slices.Contains(winner.Tags, tag) {
				winner.Tags = append(winner.Tags, tag)
			}
		}
		for _, ft := range loser.FinishedAt {
			found := false
			for _, wft := range winner.FinishedAt {
				if wft.Equal(ft) {
					found = true
					break
				}
			}
			if !found {
				winner.FinishedAt = append(winner.FinishedAt, ft)
			}
		}
		for shelf, pos := range loser.ShelfPositions {
			if _, ok := winner.ShelfPositions[shelf]; !ok {
				winner.ShelfPositions[shelf] = pos
			}
		}
		if statusRank(loser.Status) > statusRank(winner.Status) {
			winner.Status = loser.Status
		}
		if winner.Rating == nil && loser.Rating != nil {
			winner.Rating = loser.Rating
		}
		if loser.CurrentPage > winner.CurrentPage {
			winner.CurrentPage = loser.CurrentPage
			winner.ProgressMode = loser.ProgressMode
		}
		if loser.ProgressPercent > winner.ProgressPercent {
			winner.ProgressPercent = loser.ProgressPercent
		}
	}

	if !winnerOwned && len(ownedLosers) == 0 {
		return nil, nil
	}

	if statusOverride != nil && *statusOverride != "" {
		winner.Status = *statusOverride
	}

	if err = s.books.UpsertUserBook(ctx, *winner); err != nil {
		return nil, fmt.Errorf("upsert winner for user %s: %w", userID, err)
	}

	var deletedKeys []string
	for _, loserID := range ownedLosers {
		keys, repointErr := s.bookFiles.RepointAndDedup(
			ctx, userID, loserID, winnerBookID,
		)
		if repointErr != nil {
			return deletedKeys, fmt.Errorf(
				"repoint files loser %s user %s: %w", loserID, userID, repointErr,
			)
		}
		deletedKeys = append(deletedKeys, keys...)
	}

	winnerState, err := s.readingState.Get(ctx, userID, winnerBookID)
	if err != nil && !errors.Is(err, database.ErrResourceNotFound) {
		return deletedKeys, fmt.Errorf(
			"get winner reading state user %s: %w", userID, err,
		)
	}
	for _, loserID := range ownedLosers {
		loserState, loserErr := s.readingState.Get(ctx, userID, loserID)
		if errors.Is(loserErr, database.ErrResourceNotFound) {
			continue
		}
		if loserErr != nil {
			return deletedKeys, fmt.Errorf(
				"get reading state loser %s user %s: %w", loserID, userID, loserErr,
			)
		}
		if winnerState == nil {
			copied := *loserState
			copied.BookID = winnerBookID
			// The loser's positions need not exist in the winner's file.
			copied.KoboLocation = nil
			copied.Position = nil
			if upsertErr := s.readingState.Upsert(ctx, copied); upsertErr != nil {
				return deletedKeys, fmt.Errorf(
					"upsert reading state loser %s user %s: %w",
					loserID, userID, upsertErr,
				)
			}
			winnerState = &copied
		}
		if delErr := s.readingState.DeleteByBook(ctx, userID, loserID); delErr != nil {
			return deletedKeys, fmt.Errorf(
				"delete reading state loser %s user %s: %w", loserID, userID, delErr,
			)
		}
	}

	for _, loserID := range ownedLosers {
		if delErr := s.books.DeleteUserBook(ctx, userID, loserID); delErr != nil {
			return deletedKeys, fmt.Errorf(
				"delete user_book loser %s user %s: %w", loserID, userID, delErr,
			)
		}
	}

	return deletedKeys, nil
}

// MergeBooks consolidates loserBookIDs into winnerBookID for every owning user,
// then deletes the loser catalog rows and applies the resolved overrides.
// resolvedStatus applies only to the caller's entry. R2 objects are deleted
// only when no other row references them.
//
//nolint:gocognit // global multi-entity merge; cannot split further
func (s *BookService) MergeBooks(
	ctx context.Context,
	callerID string,
	winnerBookID uuid.UUID,
	loserBookIDs []uuid.UUID,
	resolvedMetadata *domain.Book,
	resolvedCoverSourceBookID *uuid.UUID,
	resolvedStatus *string,
) (uint32, []string, error) {
	allIDs := append([]uuid.UUID{winnerBookID}, loserBookIDs...)
	for _, id := range allIDs {
		if _, err := s.books.GetBookByID(ctx, id); err != nil {
			return 0, nil, err
		}
	}
	if len(loserBookIDs) == 0 {
		return 0, nil, nil
	}

	mergedSeries := s.seriesForMerge(ctx, winnerBookID, loserBookIDs)
	affectedUsers, err := s.books.ListUserBookOwners(ctx, allIDs)
	if err != nil {
		return 0, nil, fmt.Errorf("list affected users: %w", err)
	}
	callerIncluded := false
	for _, uid := range affectedUsers {
		if uid == callerID {
			callerIncluded = true
			break
		}
	}
	if !callerIncluded {
		affectedUsers = append(affectedUsers, callerID)
	}

	var allDeletedKeys []string
	for _, uid := range affectedUsers {
		var override *string
		if uid == callerID {
			override = resolvedStatus
		}
		keys, consolidateErr := s.consolidateUserBookData(
			ctx, uid, winnerBookID, loserBookIDs, override,
		)
		if consolidateErr != nil {
			return 0, affectedUsers, consolidateErr
		}
		allDeletedKeys = append(allDeletedKeys, keys...)
	}

	var totalDeletedFiles uint32
	seen := make(map[string]bool, len(allDeletedKeys))
	for _, key := range allDeletedKeys {
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		totalDeletedFiles++
		remaining, countErr := s.bookFiles.CountByStorageKey(ctx, key)
		if countErr != nil {
			s.logger.Warn("failed to count references for book file",
				"key", key, "err", countErr)
			continue
		}
		if remaining > 0 {
			continue
		}
		if delErr := storage.DeleteWithRetry(ctx, s.objectStore, key); delErr != nil {
			s.logger.Error("failed to delete book file from object store",
				"key", key, "err", delErr)
		}
	}

	// The cover is often that of a loser, so before those are gone.
	if resolvedCoverSourceBookID != nil &&
		*resolvedCoverSourceBookID != winnerBookID {
		if coverErr := s.applyCoverSource(
			ctx, winnerBookID, *resolvedCoverSourceBookID,
		); coverErr != nil {
			return totalDeletedFiles, affectedUsers, fmt.Errorf(
				"apply resolved cover: %w", coverErr,
			)
		}
	}

	for _, loserID := range loserBookIDs {
		if _, delErr := s.books.DeleteOrphanedBook(ctx, loserID); delErr != nil {
			return totalDeletedFiles, affectedUsers, fmt.Errorf(
				"delete orphaned book for loser %s: %w", loserID, delErr,
			)
		}
	}

	if updateErr := s.applyMergedMetadata(
		ctx, winnerBookID, resolvedMetadata, mergedSeries,
	); updateErr != nil {
		return totalDeletedFiles, affectedUsers, updateErr
	}

	return totalDeletedFiles, affectedUsers, nil
}

// applyCoverSource copies the source book's cover onto the winner and
// refreshes its R2 cover cache.
func (s *BookService) applyCoverSource(
	ctx context.Context,
	winnerBookID uuid.UUID,
	sourceBookID uuid.UUID,
) error {
	source, err := s.books.GetBookByID(ctx, sourceBookID)
	if err != nil {
		return fmt.Errorf("load cover source book: %w", err)
	}

	winner, err := s.books.GetBookByID(ctx, winnerBookID)
	if err != nil {
		return fmt.Errorf("load winner book for cover update: %w", err)
	}

	winner.CoverURL = source.CoverURL
	if updateErr := s.books.UpdateBookByID(ctx, *winner); updateErr != nil {
		return fmt.Errorf("write cover_url to winner: %w", updateErr)
	}

	if winner.CoverURL != nil && *winner.CoverURL != "" {
		cacheErr := s.cacheCoverFromURL(ctx, winnerBookID, *winner.CoverURL)
		if cacheErr != nil {
			s.logger.Warn("failed to cache merged book cover",
				"bookID", winnerBookID, "err", cacheErr)
		}
		return nil
	}

	if clearErr := s.clearCoverCache(ctx, winnerBookID); clearErr != nil {
		s.logger.Warn("failed to clear book cover cache",
			"bookID", winnerBookID, "err", clearErr)
	}
	return nil
}
