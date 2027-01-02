// Package mcp exposes the books app's read tools over MCP.
package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/apps/books/api/internal/services/positions"
	"tools.xdoubleu.com/common/api/connecttools"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/contexttools"
	"tools.xdoubleu.com/common/api/mcptools"
)

type mcpProgressArgs struct {
	DateStart string `json:"date_start,omitempty" jsonschema:"window start (YYYY-MM-DD)"`
	DateEnd   string `json:"date_end,omitempty"   jsonschema:"window end (YYYY-MM-DD)"`
}

type mcpQueryArgs struct {
	Query string `json:"query" jsonschema:"search query"`
}

type mcpSearchLibraryArgs struct {
	Query string `json:"query"          jsonschema:"search query"`
	Page  int32  `json:"page,omitempty" jsonschema:"page number, default 1 (20 per page)"`
}

type mcpSeriesArgs struct {
	Name string `json:"name" jsonschema:"exact series name"`
}

type mcpExternalBookArgs struct {
	Provider   string `json:"provider"    jsonschema:"provider (unicat|hardcover)"`
	ProviderID string `json:"provider_id" jsonschema:"provider's book id"`
}

type mcpBookIDArgs struct {
	BookID string `json:"book_id" jsonschema:"catalog book id"`
}

type mcpBookSourcesArgs struct {
	BookID         string `json:"book_id"                   jsonschema:"catalog book id"`
	OverrideTitle  string `json:"override_title,omitempty"  jsonschema:"override title"`
	OverrideAuthor string `json:"override_author,omitempty" jsonschema:"override author"`
}

type mcpSourcesArgs struct {
	Sources []string `json:"sources" jsonschema:"source set e.g. [unicat]"`
}

type mcpBookFileArgs struct {
	BookID string `json:"book_id"          jsonschema:"catalog book id"`
	Format string `json:"format,omitempty" jsonschema:"format (epub|pdf|kepub)"`
}

type mcpDeviceIDArgs struct {
	ID string `json:"id" jsonschema:"Kobo device id"`
}

// tools adapts the books services to MCP tool signatures.
type tools struct {
	books        *services.BookService
	library      *services.LibraryService
	progress     *services.ProgressService
	wikidata     *services.WikidataSeriesService
	catalog      *services.CatalogService
	coverBaseURL string
	account      Account
}

// Account returns who a user of the server with the tools is in Books.
type Account func(ctx context.Context, userID string) (string, error)

// Register exposes the books app's read-only tools on the combined apps MCP
// server. Every tool returns the calling user's own library data; the catalog
// tools need an admin.
func Register(
	add *mcptools.Tools,
	svc *services.Services,
	coverBaseURL string,
	account Account,
) {
	t := &tools{
		books:        svc.Books,
		library:      svc.Library,
		progress:     svc.Progress,
		wikidata:     svc.WikidataSeries,
		catalog:      svc.Catalog,
		coverBaseURL: coverBaseURL,
		account:      account,
	}
	registerReadingLibraryTools(add, t)
	registerReadingCatalogTools(add, t)
}

func caller(ctx context.Context) *shareddomain.User {
	return contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
}

func registerReadingLibraryTools(add *mcptools.Tools, h *tools) {
	mcptools.AddReadTool(add.Users(), "books_get_library",
		"The user's full library: reading/wishlist/finished shelves, with each "+
			"book's formats and read suggestion (pdf for iPad/laptop when "+
			"figure-heavy, else epub for phone/Kobo).",
		h.mcpGetLibrary)
	mcptools.AddReadTool(add.Users(), "books_get_books_progress",
		"Reading-progress graph data over a date window.", h.mcpGetBooksProgress)
	mcptools.AddReadTool(add.Users(), "books_search_library",
		"Search the user's library by text.", h.mcpSearchLibrary)
	mcptools.AddReadTool(add.Users(), "books_search_external",
		"Search external metadata providers for a book.", h.mcpSearchExternal)
	mcptools.AddReadTool(add.Users(), "books_get_external_book",
		"Fetch one external provider's metadata for a book.",
		h.mcpGetExternalBook)
	mcptools.AddReadTool(add.Users(), "books_get_reading_state",
		"The latest reading position for a book: percent, neutral position "+
			"(href+offset, page, or both for a PDF-sourced book), when it was "+
			"read, and for a physical copy its page and the sentence there.",
		h.mcpGetReadingState)
	mcptools.AddReadTool(add.Users(), "books_get_series",
		"A series' volumes in order: the user's books plus Hardcover volumes "+
			"they don't have.", h.mcpGetSeries)
	mcptools.AddReadTool(add.Users(), "books_compare_series_sources",
		"How Wikidata's series for the user's books compare with Hardcover's "+
			"(the one shown): counts and books per bucket agree, disagree, "+
			"hardcover_only (feeds Wikidata contributions) and wikidata_only.",
		h.mcpCompareSeriesSources)
}

func registerReadingCatalogTools(add *mcptools.Tools, h *tools) {
	mcptools.AddReadTool(add, "books_list_resync_proposals",
		"Catalog books that differ from an external source (resync wizard).",
		h.mcpListResyncProposals)
	mcptools.AddReadTool(add, "books_get_book_sources",
		"Live-fetch one book's candidates from every configured source.",
		h.mcpGetBookSources)
	mcptools.AddReadTool(add, "books_get_source_stats",
		"Per-source metadata coverage over the whole catalog, plus how Wikidata's "+
			"series compare with Hardcover's (counts, as books_compare_series_sources).",
		h.mcpGetSourceStats)
	mcptools.AddReadTool(add, "books_list_books_in_exact_sources",
		"Catalog books found by exactly the given set of sources.",
		h.mcpListBooksInExactSources)
	mcptools.AddReadTool(add, "books_find_duplicates",
		"Groups of library entries judged to be the same book.",
		h.mcpFindDuplicates)
	mcptools.AddReadTool(add.Users(), "books_get_book_file",
		"A time-limited download URL for a book's file.", h.mcpGetBookFile)
	mcptools.AddReadTool(add.Users(), "books_get_kepub_status",
		"Whether a book has EPUB/PDF and its KEPUB conversion status.",
		h.mcpGetKEPUBStatus)
	mcptools.AddReadTool(add.Users(), "books_list_kobo_devices",
		"The user's registered Kobo devices.", h.mcpListKoboDevices)
	mcptools.AddReadTool(add.Users(), "books_get_kobo_device_logs",
		"Captured request/response logs for a Kobo device.",
		h.mcpGetKoboDeviceLogs)
	mcptools.AddReadTool(add.Users(), "books_list_kobo_store_books",
		"Kobo store (bol.com) books seen through the user's Kobo: library "+
			"match, ownership, and the last reading state mirrored from the "+
			"Kobo with its outcome.", h.mcpListKoboStoreBooks)
}

func mapError(err error) error {
	return connecttools.MapError(
		err,
		connecttools.Code(services.ErrProposalNotFound, connect.CodeNotFound),
		connecttools.Code(services.ErrExternalNotFound, connect.CodeNotFound),
		connecttools.Code(services.ErrDerivedTag, connect.CodeInvalidArgument),
		connecttools.Code(services.ErrEmptyTag, connect.CodeInvalidArgument),
		connecttools.Code(services.ErrInvalidShelf, connect.CodeInvalidArgument),
		connecttools.Code(
			services.ErrInvalidReadingSource,
			connect.CodeInvalidArgument,
		),
		connecttools.Code(
			positions.ErrInvalidPhysicalCopy,
			connect.CodeInvalidArgument,
		),
		connecttools.Code(services.ErrInvalidFormat, connect.CodeInvalidArgument),
		connecttools.Code(services.ErrUnrecognizedBook, connect.CodeInvalidArgument),
		connecttools.Code(services.ErrUnknownSources, connect.CodeInvalidArgument),
		connecttools.Code(services.ErrFileTooLarge, connect.CodeResourceExhausted),
		connecttools.Code(services.ErrInvalidUploadID, connect.CodePermissionDenied),
		connecttools.Code(services.ErrUploadMissing, connect.CodeFailedPrecondition),
		connecttools.Code(services.ErrUnauthenticated, connect.CodeUnauthenticated),
		connecttools.Code(services.ErrAdminRequired, connect.CodePermissionDenied),
		connecttools.Code(services.ErrMetadataRequired, connect.CodeInvalidArgument),
		connecttools.Code(services.ErrISBNLength, connect.CodeInvalidArgument),
		connecttools.Code(services.ErrISBNDigits, connect.CodeInvalidArgument),
		connecttools.Code(services.ErrSeriesNameRequired, connect.CodeInvalidArgument),
		connecttools.Code(services.ErrInvalidDeviceID, connect.CodeInvalidArgument),
	)
}

func parseBookID(rawBookID string) (uuid.UUID, error) {
	bookID, err := uuid.Parse(rawBookID)
	if err != nil {
		return uuid.UUID{}, connect.NewError(
			connect.CodeInvalidArgument,
			fmt.Errorf("invalid book_id: %w", err).Error(),
		)
	}
	return bookID, nil
}

// authed returns who calls, as Books knows them, or the unauthenticated error.
func (h *tools) authed(ctx context.Context) (string, error) {
	user := caller(ctx)
	if user == nil {
		return "", mapError(services.ErrUnauthenticated)
	}
	return h.account(ctx, user.ID)
}

// authedBook is authed plus the parsed book_id argument.
func (h *tools) authedBook(
	ctx context.Context, rawBookID string,
) (string, uuid.UUID, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return "", uuid.Nil, err
	}
	bookID, err := parseBookID(rawBookID)
	if err != nil {
		return "", uuid.Nil, err
	}
	return userID, bookID, nil
}

func (h *tools) mcpGetLibrary(
	ctx context.Context, _ mcptools.NoArgs,
) (any, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	data, err := h.books.LibraryView(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	return &getLibraryResponse{
		Library: libraryFrom(data, h.coverBaseURL),
	}, nil
}

func (h *tools) mcpGetBooksProgress(
	ctx context.Context, args mcpProgressArgs,
) (any, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	start, end := services.ParseProgressRange(args.DateStart, args.DateEnd)
	labels, values, err := h.progress.GetByDates(ctx, userID, start, end)
	if err != nil {
		return nil, mapError(err)
	}
	return &getBooksProgressResponse{
		Progress: booksProgressResponse{
			Labels:    sourceStrings(labels),
			Values:    sourceStrings(values),
			DateStart: start.Format(domain.ProgressDateFormat),
			DateEnd:   end.Format(domain.ProgressDateFormat),
		},
	}, nil
}

func (h *tools) mcpSearchLibrary(
	ctx context.Context, args mcpSearchLibraryArgs,
) (any, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	if args.Query == "" {
		return &searchLibraryResponse{Books: []userBook{}, HasMore: false}, nil
	}
	limit, offset := searchLibraryPage(args.Page)
	results, hasMore, err := h.books.SearchLibrary(
		ctx, userID, args.Query, limit, offset,
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &searchLibraryResponse{
		Books:   userBooksFrom(results, h.coverBaseURL),
		HasMore: hasMore,
	}, nil
}

func searchLibraryPage(page int32) (int32, int32) {
	if page < 1 {
		page = 1
	}
	const pageSize = 20
	return pageSize, (page - 1) * pageSize
}

func (h *tools) mcpSearchExternal(
	ctx context.Context, args mcpQueryArgs,
) (any, error) {
	if _, err := h.authed(ctx); err != nil {
		return nil, err
	}
	if args.Query == "" {
		return &searchExternalResponse{Results: []externalBookResult{}}, nil
	}
	results := services.FilterExternalByQuery(
		args.Query, h.books.SearchExternal(ctx, args.Query),
	)
	return &searchExternalResponse{
		Results: externalBooksFrom(results),
	}, nil
}

func (h *tools) mcpGetSeries(
	ctx context.Context, args mcpSeriesArgs,
) (any, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(args.Name)
	if name == "" {
		return nil, mapError(services.ErrSeriesNameRequired)
	}
	view, err := h.books.GetSeries(ctx, userID, name)
	if err != nil {
		return nil, mapError(err)
	}
	resp := seriesFrom(view, h.coverBaseURL)
	return &resp, nil
}

func (h *tools) mcpGetExternalBook(
	ctx context.Context, args mcpExternalBookArgs,
) (any, error) {
	if _, err := h.authed(ctx); err != nil {
		return nil, err
	}
	book, err := h.books.GetExternal(ctx, args.Provider, args.ProviderID)
	if err != nil {
		return nil, mapError(err)
	}
	result := externalBookFrom(*book)
	return &getExternalBookResponse{Result: &result}, nil
}

func (h *tools) mcpGetReadingState(
	ctx context.Context, args mcpBookIDArgs,
) (any, error) {
	userID, bookID, err := h.authedBook(ctx, args.BookID)
	if err != nil {
		return nil, err
	}
	view, err := h.library.ReadingState(ctx, userID, bookID)
	if err != nil {
		return nil, mapError(err)
	}
	resp := readingStateFrom(view)
	return &resp, nil
}

func (h *tools) mcpListResyncProposals(
	ctx context.Context, _ mcptools.NoArgs,
) (any, error) {
	proposals, err := h.catalog.ListResyncProposals(ctx, caller(ctx))
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]resyncProposal, len(proposals))
	for i, p := range proposals {
		out[i] = resyncProposalFrom(p)
	}
	return &listResyncProposalsResponse{Proposals: out}, nil
}

func (h *tools) mcpGetBookSources(
	ctx context.Context, args mcpBookSourcesArgs,
) (any, error) {
	user := caller(ctx)
	bookID, err := parseBookID(args.BookID)
	if err != nil {
		return nil, err
	}
	proposal, err := h.catalog.GetBookSources(
		ctx, user, bookID, args.OverrideTitle, args.OverrideAuthor,
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &getBookSourcesResponse{Proposal: resyncProposalFrom(proposal)}, nil
}

func (h *tools) mcpGetSourceStats(
	ctx context.Context, _ mcptools.NoArgs,
) (any, error) {
	stats, series, err := h.catalog.GetSourceStatsWithSeries(ctx, caller(ctx))
	if err != nil {
		return nil, mapError(err)
	}
	resp := sourceStatsFrom(stats, series)
	return &resp, nil
}

func (h *tools) mcpListBooksInExactSources(
	ctx context.Context, args mcpSourcesArgs,
) (any, error) {
	books, err := h.catalog.ListBooksInExactSources(ctx, caller(ctx), args.Sources)
	if err != nil {
		return nil, mapError(err)
	}
	resp := booksInExactSourcesFrom(books, h.coverBaseURL)
	return &resp, nil
}

func (h *tools) mcpFindDuplicates(
	ctx context.Context, _ mcptools.NoArgs,
) (any, error) {
	groups, err := h.catalog.FindDuplicates(ctx, caller(ctx))
	if err != nil {
		return nil, mapError(err)
	}
	resp := duplicatesFrom(groups, h.coverBaseURL)
	return &resp, nil
}

func (h *tools) mcpGetBookFile(
	ctx context.Context, args mcpBookFileArgs,
) (any, error) {
	userID, bookID, err := h.authedBook(ctx, args.BookID)
	if err != nil {
		return nil, err
	}
	result, err := h.books.GetBookFile(ctx, userID, bookID, args.Format)
	if err != nil {
		return nil, mapError(err)
	}
	return &getBookFileResponse{
		URL:       result.URL,
		ExpiresAt: result.ExpiresAt.Format(time.RFC3339),
		Format:    result.Format,
	}, nil
}

func (h *tools) mcpGetKEPUBStatus(
	ctx context.Context, args mcpBookIDArgs,
) (any, error) {
	userID, bookID, err := h.authedBook(ctx, args.BookID)
	if err != nil {
		return nil, err
	}
	view, err := h.library.KEPUBStatus(ctx, userID, bookID)
	if err != nil {
		return nil, mapError(err)
	}
	return &getKEPUBStatusResponse{
		HasEpub:     view.HasEPUB,
		HasPdf:      view.HasPDF,
		KepubStatus: view.KepubStatus,
	}, nil
}

func (h *tools) mcpListKoboDevices(
	ctx context.Context, _ mcptools.NoArgs,
) (any, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	devices, err := h.library.KoboDevices(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]koboDevice, len(devices))
	for i, d := range devices {
		out[i] = koboDeviceFrom(d)
	}
	return &listKoboDevicesResponse{Devices: out}, nil
}

func (h *tools) mcpListKoboStoreBooks(
	ctx context.Context, _ mcptools.NoArgs,
) (any, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	books, err := h.books.ListKoboStoreBooks(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]koboStoreBook, len(books))
	for i, b := range books {
		out[i] = koboStoreBookFrom(b)
	}
	return &listKoboStoreBooksResponse{Books: out}, nil
}

func (h *tools) mcpGetKoboDeviceLogs(
	ctx context.Context, args mcpDeviceIDArgs,
) (any, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	deviceID, err := uuid.Parse(args.ID)
	if err != nil {
		return nil, mapError(services.ErrInvalidDeviceID)
	}
	entries, err := h.library.KoboDeviceLogs(ctx, userID, deviceID)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]koboLogEntry, len(entries))
	for i, e := range entries {
		out[i] = koboLogEntryFrom(e)
	}
	return &getKoboDeviceLogsResponse{Entries: out}, nil
}

type mcpEmpty struct{}

func (h *tools) mcpCompareSeriesSources(
	ctx context.Context, _ mcpEmpty,
) (any, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	cmp, err := h.wikidata.CompareSeriesSources(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	return comparisonFrom(cmp), nil
}

func comparisonFrom(c *services.SeriesComparison) *seriesComparisonResult {
	buckets := map[string][]domain.SeriesSources{
		services.ComparisonAgree:         c.Agree,
		services.ComparisonDisagree:      c.Disagree,
		services.ComparisonHardcoverOnly: c.HardcoverOnly,
		services.ComparisonWikidataOnly:  c.WikidataOnly,
	}
	counts := map[string]int{}
	books := map[string][]seriesComparisonBook{}
	for name, list := range buckets {
		counts[name] = len(list)
		items := make([]seriesComparisonBook, 0, len(list))
		for _, b := range list {
			items = append(items, seriesComparisonBook{
				Title:     b.Title,
				Authors:   strings.Join(b.Authors, ", "),
				Hardcover: seriesLabel(b.HardcoverName, b.HardcoverPosition),
				Wikidata:  seriesLabel(b.WikidataName, b.WikidataPosition),
			})
		}
		books[name] = items
	}
	return &seriesComparisonResult{
		Counts:    counts,
		Books:     books,
		Unchecked: c.Unchecked,
	}
}

func seriesLabel(name *string, position *float64) string {
	if name == nil {
		return ""
	}
	if position == nil {
		return *name
	}
	return fmt.Sprintf("%s #%g", *name, *position)
}
