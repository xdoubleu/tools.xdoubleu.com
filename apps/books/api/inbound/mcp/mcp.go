// Package mcp exposes the books app's read RPCs as MCP tools.
package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"tools.xdoubleu.com/apps/books/api/inbound/protomap"
	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	booksv1 "tools.xdoubleu.com/gen/books/v1"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/mcptools"
)

type mcpProgressArgs struct {
	DateStart string `json:"date_start,omitempty" jsonschema:"window start (YYYY-MM-DD)"`
	DateEnd   string `json:"date_end,omitempty"   jsonschema:"window end (YYYY-MM-DD)"`
}

type mcpQueryArgs struct {
	Query string `json:"query" jsonschema:"search query"`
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

// Register exposes the books app's read-only RPCs on the combined apps MCP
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

func mcpOptStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// authed returns who calls, as Books knows them, or the unauthenticated error.
func (h *tools) authed(ctx context.Context) (string, error) {
	user := caller(ctx)
	if user == nil {
		return "", protomap.MapError(services.ErrUnauthenticated)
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
	bookID, err := protomap.ParseBookID(rawBookID)
	if err != nil {
		return "", uuid.Nil, err
	}
	return userID, bookID, nil
}

func (h *tools) mcpGetLibrary(
	ctx context.Context, _ mcptools.NoArgs,
) (proto.Message, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	data, err := h.books.LibraryView(ctx, userID)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return &booksv1.GetLibraryResponse{
		Library: protomap.LibraryResponse(data, h.coverBaseURL),
	}, nil
}

func (h *tools) mcpGetBooksProgress(
	ctx context.Context, args mcpProgressArgs,
) (proto.Message, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	start, end := services.ParseProgressRange(args.DateStart, args.DateEnd)
	labels, values, err := h.progress.GetByDates(ctx, userID, start, end)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return &booksv1.GetBooksProgressResponse{
		Progress: protomap.ProgressResponse(labels, values, start, end),
	}, nil
}

func (h *tools) mcpSearchLibrary(
	ctx context.Context, args mcpQueryArgs,
) (proto.Message, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	if args.Query == "" {
		return &booksv1.SearchLibraryResponse{Books: []*booksv1.UserBook{}}, nil
	}
	results, hasMore, err := h.books.SearchLibrary(ctx, userID, args.Query, 0, 0)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return &booksv1.SearchLibraryResponse{
		Books:   protomap.ProtoUserBooks(results, h.coverBaseURL),
		HasMore: hasMore,
	}, nil
}

func (h *tools) mcpSearchExternal(
	ctx context.Context, args mcpQueryArgs,
) (proto.Message, error) {
	if _, err := h.authed(ctx); err != nil {
		return nil, err
	}
	if args.Query == "" {
		return &booksv1.SearchExternalResponse{
			Results: []*booksv1.ExternalBookResult{},
		}, nil
	}
	results := services.FilterExternalByQuery(
		args.Query, h.books.SearchExternal(ctx, args.Query),
	)
	return protomap.ExternalBooksResponse(results), nil
}

func (h *tools) mcpGetSeries(
	ctx context.Context, args mcpSeriesArgs,
) (proto.Message, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(args.Name)
	if name == "" {
		return nil, protomap.MapError(services.ErrSeriesNameRequired)
	}
	view, err := h.books.GetSeries(ctx, userID, name)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return protomap.SeriesResponse(view, h.coverBaseURL), nil
}

func (h *tools) mcpGetExternalBook(
	ctx context.Context, args mcpExternalBookArgs,
) (proto.Message, error) {
	if _, err := h.authed(ctx); err != nil {
		return nil, err
	}
	book, err := h.books.GetExternal(ctx, args.Provider, args.ProviderID)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return protomap.ExternalBookResponse(*book), nil
}

func (h *tools) mcpGetReadingState(
	ctx context.Context, args mcpBookIDArgs,
) (proto.Message, error) {
	userID, bookID, err := h.authedBook(ctx, args.BookID)
	if err != nil {
		return nil, err
	}
	view, err := h.library.ReadingState(ctx, userID, bookID)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return protomap.ReadingStateResponse(view), nil
}

func (h *tools) mcpListResyncProposals(
	ctx context.Context, _ mcptools.NoArgs,
) (proto.Message, error) {
	proposals, err := h.catalog.ListResyncProposals(ctx, caller(ctx))
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return protomap.ResyncProposalsResponse(proposals), nil
}

func (h *tools) mcpGetBookSources(
	ctx context.Context, args mcpBookSourcesArgs,
) (proto.Message, error) {
	user := caller(ctx)
	bookID, err := protomap.ParseBookID(args.BookID)
	if err != nil {
		return nil, err
	}
	proposal, err := h.catalog.GetBookSources(
		ctx, user, bookID, args.OverrideTitle, args.OverrideAuthor,
	)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return protomap.BookSourcesResponse(proposal), nil
}

func (h *tools) mcpGetSourceStats(
	ctx context.Context, _ mcptools.NoArgs,
) (proto.Message, error) {
	stats, series, err := h.catalog.GetSourceStatsWithSeries(ctx, caller(ctx))
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return protomap.SourceStatsResponse(stats, series), nil
}

func (h *tools) mcpListBooksInExactSources(
	ctx context.Context, args mcpSourcesArgs,
) (proto.Message, error) {
	books, err := h.catalog.ListBooksInExactSources(ctx, caller(ctx), args.Sources)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return protomap.BooksInExactSourcesResponse(books, h.coverBaseURL), nil
}

func (h *tools) mcpFindDuplicates(
	ctx context.Context, _ mcptools.NoArgs,
) (proto.Message, error) {
	groups, err := h.catalog.FindDuplicates(ctx, caller(ctx))
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return protomap.DuplicatesResponse(groups, h.coverBaseURL), nil
}

func (h *tools) mcpGetBookFile(
	ctx context.Context, args mcpBookFileArgs,
) (proto.Message, error) {
	userID, bookID, err := h.authedBook(ctx, args.BookID)
	if err != nil {
		return nil, err
	}
	result, err := h.books.GetBookFile(ctx, userID, bookID, args.Format)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return protomap.BookFileResponse(result), nil
}

func (h *tools) mcpGetKEPUBStatus(
	ctx context.Context, args mcpBookIDArgs,
) (proto.Message, error) {
	userID, bookID, err := h.authedBook(ctx, args.BookID)
	if err != nil {
		return nil, err
	}
	view, err := h.library.KEPUBStatus(ctx, userID, bookID)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return protomap.KEPUBStatusResponse(view), nil
}

func (h *tools) mcpListKoboDevices(
	ctx context.Context, _ mcptools.NoArgs,
) (proto.Message, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	devices, err := h.library.KoboDevices(ctx, userID)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return protomap.KoboDevicesResponse(devices), nil
}

func (h *tools) mcpListKoboStoreBooks(
	ctx context.Context, _ mcptools.NoArgs,
) (proto.Message, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	books, err := h.books.ListKoboStoreBooks(ctx, userID)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return protomap.KoboStoreBooksResponse(books), nil
}

func (h *tools) mcpGetKoboDeviceLogs(
	ctx context.Context, args mcpDeviceIDArgs,
) (proto.Message, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	deviceID, err := uuid.Parse(args.ID)
	if err != nil {
		return nil, protomap.MapError(services.ErrInvalidDeviceID)
	}
	entries, err := h.library.KoboDeviceLogs(ctx, userID, deviceID)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return protomap.KoboLogsResponse(entries), nil
}

type mcpEmpty struct{}

func (h *tools) mcpCompareSeriesSources(
	ctx context.Context, _ mcpEmpty,
) (proto.Message, error) {
	userID, err := h.authed(ctx)
	if err != nil {
		return nil, err
	}
	cmp, err := h.wikidata.CompareSeriesSources(ctx, userID)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	out, err := structpb.NewStruct(comparisonJSON(cmp))
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return out, nil
}

func comparisonJSON(c *services.SeriesComparison) map[string]any {
	buckets := map[string][]domain.SeriesSources{
		services.ComparisonAgree:         c.Agree,
		services.ComparisonDisagree:      c.Disagree,
		services.ComparisonHardcoverOnly: c.HardcoverOnly,
		services.ComparisonWikidataOnly:  c.WikidataOnly,
	}
	counts := map[string]any{}
	books := map[string]any{}
	for name, list := range buckets {
		counts[name] = float64(len(list))
		items := make([]any, 0, len(list))
		for _, b := range list {
			items = append(items, map[string]any{
				"title":     b.Title,
				"authors":   strings.Join(b.Authors, ", "),
				"hardcover": seriesLabel(b.HardcoverName, b.HardcoverPosition),
				"wikidata":  seriesLabel(b.WikidataName, b.WikidataPosition),
			})
		}
		books[name] = items
	}
	return map[string]any{
		"counts":    counts,
		"books":     books,
		"unchecked": float64(c.Unchecked),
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
