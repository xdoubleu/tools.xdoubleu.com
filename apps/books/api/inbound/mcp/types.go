package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/apps/books/api/internal/services/kobodevices"
)

type readSuggestion struct {
	Format      string `json:"format"`
	FigureCount int    `json:"figure_count"`
	Pages       int    `json:"pages"`
}

type book struct {
	ID                string   `json:"id"`
	Title             string   `json:"title"`
	Authors           []string `json:"authors"`
	ISBN13            string   `json:"isbn13,omitempty"`
	CoverURL          string   `json:"cover_url,omitempty"`
	Description       string   `json:"description,omitempty"`
	PageCount         int      `json:"page_count,omitempty"`
	SourceURL         string   `json:"source_url,omitempty"`
	HasContent        bool     `json:"has_content"`
	SeriesName        string   `json:"series_name,omitempty"`
	SeriesPosition    *float64 `json:"series_position,omitempty"`
	SeriesTotal       int      `json:"series_total,omitempty"`
	SeriesPositionEnd *float64 `json:"series_position_end,omitempty"`
}

type userBook struct {
	ID                string            `json:"id"`
	UserID            string            `json:"user_id"`
	BookID            string            `json:"book_id"`
	Book              *book             `json:"book,omitempty"`
	Status            string            `json:"status"`
	Tags              []string          `json:"tags"`
	Rating            int               `json:"rating"`
	FinishedAt        []string          `json:"finished_at"`
	AddedAt           string            `json:"added_at"`
	UpdatedAt         string            `json:"updated_at"`
	ProgressMode      string            `json:"progress_mode"`
	CurrentPage       int               `json:"current_page"`
	ProgressPercent   int               `json:"progress_percent"`
	Formats           []string          `json:"formats"`
	FileVersions      map[string]string `json:"file_versions"`
	ReadSuggestion    *readSuggestion   `json:"read_suggestion,omitempty"`
	PhysicalPageCount int               `json:"physical_page_count,omitempty"`
}

type bookShelf struct {
	Name  string     `json:"name"`
	Books []userBook `json:"books"`
}

type libraryResponse struct {
	Reading  []userBook  `json:"reading"`
	Wishlist []userBook  `json:"wishlist"`
	Finished []userBook  `json:"finished"`
	Shelves  []bookShelf `json:"shelves"`
}

type getLibraryResponse struct {
	Library libraryResponse `json:"library"`
}

type booksProgressResponse struct {
	Labels    []string `json:"labels"`
	Values    []string `json:"values"`
	DateStart string   `json:"date_start"`
	DateEnd   string   `json:"date_end"`
}

type getBooksProgressResponse struct {
	Progress booksProgressResponse `json:"progress"`
}

type externalBookResult struct {
	Provider       string   `json:"provider,omitempty"`
	ProviderID     string   `json:"provider_id,omitempty"`
	Title          string   `json:"title,omitempty"`
	Authors        []string `json:"authors"`
	ISBN13         string   `json:"isbn13,omitempty"`
	CoverURL       string   `json:"cover_url,omitempty"`
	Description    string   `json:"description,omitempty"`
	SeriesName     string   `json:"series_name,omitempty"`
	SeriesPosition *float64 `json:"series_position,omitempty"`
	SeriesTotal    int      `json:"series_total,omitempty"`
}

type searchLibraryResponse struct {
	Books   []userBook `json:"books"`
	HasMore bool       `json:"has_more"`
}

type searchExternalResponse struct {
	Results []externalBookResult `json:"results"`
}

type getExternalBookResponse struct {
	Result *externalBookResult `json:"result,omitempty"`
}

type readingPosition struct {
	Href   string `json:"href,omitempty"`
	Offset int    `json:"offset,omitempty"`
	Page   int    `json:"page,omitempty"`
}

type bookReadingStateData struct {
	Source          string           `json:"source"`
	Percent         int              `json:"percent"`
	Location        string           `json:"location,omitempty"`
	UpdatedAt       string           `json:"updated_at"`
	Position        *readingPosition `json:"position,omitempty"`
	ReadAt          string           `json:"read_at,omitempty"`
	PhysicalPage    int              `json:"physical_page,omitempty"`
	PhysicalExcerpt string           `json:"physical_excerpt,omitempty"`
}

type getReadingStateResponse struct {
	State *bookReadingStateData `json:"state,omitempty"`
}

type getSeriesResponse struct {
	Name                string        `json:"name"`
	Total               int           `json:"total,omitempty"`
	Entries             []seriesEntry `json:"entries"`
	ExternalUnavailable bool          `json:"external_unavailable"`
	NotASeries          bool          `json:"not_a_series"`
}

type seriesEntry struct {
	Position  *float64            `json:"position,omitempty"`
	UserBook  *userBook           `json:"user_book,omitempty"`
	External  *externalBookResult `json:"external,omitempty"`
	CoveredBy *userBook           `json:"covered_by,omitempty"`
}

type sourceBook struct {
	Source         string   `json:"source,omitempty"`
	CoverURL       string   `json:"cover_url,omitempty"`
	Description    string   `json:"description,omitempty"`
	PageCount      int      `json:"page_count,omitempty"`
	ISBN13         string   `json:"isbn13,omitempty"`
	Title          string   `json:"title,omitempty"`
	Authors        []string `json:"authors"`
	Differs        []string `json:"differs"`
	Index          int      `json:"index,omitempty"`
	SeriesName     string   `json:"series_name,omitempty"`
	SeriesPosition *float64 `json:"series_position,omitempty"`
}

type resyncProposal struct {
	BookID  string       `json:"book_id"`
	Library sourceBook   `json:"library"`
	Sources []sourceBook `json:"sources"`
}

type listResyncProposalsResponse struct {
	Proposals []resyncProposal `json:"proposals"`
}

type getBookSourcesResponse struct {
	Proposal resyncProposal `json:"proposal"`
}

type sourceStat struct {
	Source      string `json:"source"`
	FoundCount  int    `json:"found_count"`
	UniqueCount int    `json:"unique_count"`
	MissedCount int    `json:"missed_count"`
}

type sourceComboStat struct {
	Sources []string `json:"sources"`
	Count   int      `json:"count"`
}

type seriesComparison struct {
	Agree         int `json:"agree"`
	Disagree      int `json:"disagree"`
	HardcoverOnly int `json:"hardcover_only"`
	WikidataOnly  int `json:"wikidata_only"`
	Unchecked     int `json:"unchecked"`
}

type getSourceStatsResponse struct {
	Sources          []sourceStat      `json:"sources"`
	TotalBooks       int               `json:"total_books"`
	NotFoundAnywhere int               `json:"not_found_anywhere"`
	NeverScanned     int               `json:"never_scanned"`
	Overlaps         []sourceComboStat `json:"overlaps"`
	MissedOverlaps   []sourceComboStat `json:"missed_overlaps"`
	SeriesComparison seriesComparison  `json:"series_comparison"`
}

type listBooksInExactSourcesResponse struct {
	Books []book `json:"books"`
}

type duplicateGroup struct {
	Entries []userBook `json:"entries"`
	Reason  string     `json:"reason"`
}

type findDuplicatesResponse struct {
	Groups []duplicateGroup `json:"groups"`
}

type getBookFileResponse struct {
	URL       string `json:"url"`
	ExpiresAt string `json:"expires_at"`
	Format    string `json:"format"`
}

type getKEPUBStatusResponse struct {
	HasEpub     bool   `json:"has_epub"`
	HasPdf      bool   `json:"has_pdf"`
	KepubStatus string `json:"kepub_status"`
}

type koboDevice struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Serial         string `json:"serial"`
	CreatedAt      string `json:"created_at"`
	LastSeenAt     string `json:"last_seen_at,omitempty"`
	LoggingEnabled bool   `json:"logging_enabled"`
}

type listKoboDevicesResponse struct {
	Devices []koboDevice `json:"devices"`
}

type koboStoreBook struct {
	EntitlementID  string   `json:"entitlement_id"`
	Title          string   `json:"title"`
	Authors        []string `json:"authors"`
	ISBN13         string   `json:"isbn13,omitempty"`
	Owned          bool     `json:"owned"`
	LibraryBookID  string   `json:"library_book_id,omitempty"`
	LibraryTitle   string   `json:"library_title,omitempty"`
	LastPercent    *int     `json:"last_percent,omitempty"`
	LastReadAt     string   `json:"last_read_at,omitempty"`
	LastOutcome    string   `json:"last_outcome,omitempty"`
	LastMirroredAt string   `json:"last_mirrored_at,omitempty"`
	UpdatedAt      string   `json:"updated_at"`
}

type listKoboStoreBooksResponse struct {
	Books []koboStoreBook `json:"books"`
}

type koboLogEntry struct {
	Time            string            `json:"time"`
	Method          string            `json:"method"`
	Path            string            `json:"path"`
	Query           string            `json:"query,omitempty"`
	RequestBody     string            `json:"request_body,omitempty"`
	Status          int               `json:"status"`
	ResponseBody    string            `json:"response_body,omitempty"`
	Notes           string            `json:"notes,omitempty"`
	RequestHeaders  map[string]string `json:"request_headers,omitempty"`
	ResponseHeaders map[string]string `json:"response_headers,omitempty"`
	UpstreamHeaders map[string]string `json:"upstream_headers,omitempty"`
}

type getKoboDeviceLogsResponse struct {
	Entries []koboLogEntry `json:"entries"`
}

type seriesComparisonResult struct {
	Counts    map[string]int                    `json:"counts"`
	Books     map[string][]seriesComparisonBook `json:"books"`
	Unchecked int                               `json:"unchecked"`
}

type seriesComparisonBook struct {
	Title     string `json:"title"`
	Authors   string `json:"authors"`
	Hardcover string `json:"hardcover"`
	Wikidata  string `json:"wikidata"`
}

func sourceStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func stringPtr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func coverProxyURL(bookID fmt.Stringer, coverBaseURL string) string {
	if coverBaseURL == "" {
		return ""
	}
	return coverBaseURL + "/books/api/cover/" + bookID.String()
}

func bookFrom(b *domain.Book, coverBaseURL string) *book {
	if b == nil {
		return nil
	}
	proxyURL := ""
	if b.CoverURL != nil && *b.CoverURL != "" {
		proxyURL = coverProxyURL(b.ID, coverBaseURL)
		if proxyURL != "" {
			sum := sha256.Sum256([]byte(*b.CoverURL))
			proxyURL += "?v=" + hex.EncodeToString(sum[:4])
		}
	}
	out := &book{ //nolint:exhaustruct // series fields set below
		ID:          b.ID.String(),
		Title:       b.Title,
		Authors:     sourceStrings(b.Authors),
		ISBN13:      stringPtr(b.ISBN13),
		CoverURL:    proxyURL,
		Description: stringPtr(b.Description),
		PageCount:   intPtrValue(b.PageCount),
		SourceURL:   stringPtr(b.SourceURL),
		HasContent:  b.HasContent,
	}
	if b.Series != nil {
		out.SeriesName = b.Series.Name
		out.SeriesPosition = b.Series.Position
		out.SeriesPositionEnd = b.Series.PositionEnd
		out.SeriesTotal = intPtrValue(b.Series.Total)
	}
	return out
}

func intPtrValue(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func reconcileOwnDigitalTag(tags, formats []string) []string {
	hasDigital := len(formats) > 0
	tagged := slices.Contains(tags, domain.TagOwnDigital)
	if hasDigital == tagged {
		return sourceStrings(tags)
	}
	if hasDigital {
		return append(slices.Clone(sourceStrings(tags)), domain.TagOwnDigital)
	}
	return slices.DeleteFunc(slices.Clone(sourceStrings(tags)), func(t string) bool {
		return t == domain.TagOwnDigital
	})
}

func userBookFrom(ub domain.UserBook, coverBaseURL string) userBook {
	finishedAt := make([]string, len(ub.FinishedAt))
	for i, t := range ub.FinishedAt {
		finishedAt[i] = t.Format(time.RFC3339)
	}
	fileVersions := ub.FileVersions
	if fileVersions == nil {
		fileVersions = map[string]string{}
	}
	var suggestion *readSuggestion
	if ub.ReadSuggestion != nil {
		suggestion = &readSuggestion{
			Format:      ub.ReadSuggestion.Format,
			FigureCount: ub.ReadSuggestion.FigureCount,
			Pages:       ub.ReadSuggestion.Pages,
		}
	}
	formats := sourceStrings(ub.Formats)
	return userBook{
		ID:                ub.ID.String(),
		UserID:            ub.UserID,
		BookID:            ub.BookID.String(),
		Book:              bookFrom(ub.Book, coverBaseURL),
		Status:            ub.Status,
		Tags:              reconcileOwnDigitalTag(ub.Tags, ub.Formats),
		Rating:            ratingValue(ub.Rating),
		FinishedAt:        finishedAt,
		AddedAt:           ub.AddedAt.Format(time.RFC3339),
		UpdatedAt:         ub.UpdatedAt.Format(time.RFC3339),
		ProgressMode:      ub.ProgressMode,
		CurrentPage:       ub.CurrentPage,
		ProgressPercent:   ub.ProgressPercent,
		Formats:           formats,
		FileVersions:      fileVersions,
		ReadSuggestion:    suggestion,
		PhysicalPageCount: intPtrValue(ub.PhysicalPageCount),
	}
}

func ratingValue(r *int16) int {
	if r == nil {
		return 0
	}
	return int(*r)
}

func userBooksFrom(books []domain.UserBook, coverBaseURL string) []userBook {
	out := make([]userBook, len(books))
	for i, b := range books {
		out[i] = userBookFrom(b, coverBaseURL)
	}
	return out
}

func libraryFrom(data services.LibraryView, coverBaseURL string) libraryResponse {
	shelves := make([]bookShelf, len(data.Shelves))
	for i, s := range data.Shelves {
		shelves[i] = bookShelf{
			Name:  s.Name,
			Books: userBooksFrom(s.Books, coverBaseURL),
		}
	}
	return libraryResponse{
		Reading:  userBooksFrom(data.Reading, coverBaseURL),
		Wishlist: userBooksFrom(data.Wishlist, coverBaseURL),
		Finished: userBooksFrom(data.Finished, coverBaseURL),
		Shelves:  shelves,
	}
}

func externalBookFrom(b services.SourceProposal) externalBookResult {
	return externalBookResult{
		Provider:       b.Source,
		ProviderID:     b.ISBN13,
		Title:          b.Title,
		Authors:        sourceStrings(b.Authors),
		ISBN13:         b.ISBN13,
		CoverURL:       b.CoverURL,
		Description:    b.Description,
		SeriesName:     b.SeriesName,
		SeriesPosition: b.SeriesPosition,
		SeriesTotal:    intPtrValue(b.SeriesTotal),
	}
}

func externalBooksFrom(books []services.SourceProposal) []externalBookResult {
	out := make([]externalBookResult, len(books))
	for i, b := range books {
		out[i] = externalBookFrom(b)
	}
	return out
}

func seriesFrom(view *services.SeriesView, coverBaseURL string) getSeriesResponse {
	entries := make([]seriesEntry, len(view.Entries))
	for i, e := range view.Entries {
		entry := seriesEntry{ //nolint:exhaustruct // optional books set below
			Position: e.Position,
		}
		if e.UserBook != nil {
			ub := userBookFrom(*e.UserBook, coverBaseURL)
			entry.UserBook = &ub
		}
		if e.External != nil {
			ext := externalBookFrom(*e.External)
			entry.External = &ext
		}
		if e.CoveredBy != nil {
			cb := userBookFrom(*e.CoveredBy, coverBaseURL)
			entry.CoveredBy = &cb
		}
		entries[i] = entry
	}
	return getSeriesResponse{
		Name:                view.Name,
		Total:               intPtrValue(view.Total),
		Entries:             entries,
		ExternalUnavailable: view.ExternalUnavailable,
		NotASeries:          view.NotASeries,
	}
}

func readingPositionFrom(p domain.ReadingPosition) readingPosition {
	return readingPosition{
		Href:   p.Href,
		Offset: p.Offset,
		Page:   p.Page,
	}
}

func readingStateFrom(
	view *services.ReadingStateView,
) getReadingStateResponse {
	if view == nil || view.State == nil {
		return getReadingStateResponse{} //nolint:exhaustruct // no state
	}
	state := view.State
	out := &bookReadingStateData{ //nolint:exhaustruct // optional fields set below
		Source:    state.Source,
		Percent:   state.Percent,
		Location:  stringPtr(state.Location),
		UpdatedAt: state.UpdatedAt.Format(time.RFC3339),
	}
	if state.Position != nil {
		pos := readingPositionFrom(*state.Position)
		out.Position = &pos
	}
	if state.ReadAt != nil {
		out.ReadAt = state.ReadAt.UTC().Format(time.RFC3339)
	}
	if view.HasPosition {
		out.PhysicalPage = view.PhysicalPage
		out.PhysicalExcerpt = view.PhysicalExcerpt
		pos := readingPositionFrom(view.Position)
		out.Position = &pos
	}
	return getReadingStateResponse{State: out}
}

func sourceBookFrom(p services.SourceProposal) sourceBook {
	return sourceBook{
		Source:         p.Source,
		CoverURL:       p.CoverURL,
		Description:    p.Description,
		PageCount:      p.PageCount,
		ISBN13:         p.ISBN13,
		Title:          p.Title,
		Authors:        sourceStrings(p.Authors),
		Differs:        sourceStrings(p.Differs),
		Index:          p.Index,
		SeriesName:     p.SeriesName,
		SeriesPosition: p.SeriesPosition,
	}
}

func resyncProposalFrom(p services.ResyncProposal) resyncProposal {
	sources := make([]sourceBook, len(p.Sources))
	for i, sp := range p.Sources {
		sources[i] = sourceBookFrom(sp)
	}
	return resyncProposal{
		BookID:  p.BookID,
		Library: sourceBookFrom(p.Library),
		Sources: sources,
	}
}

func sourceStatsFrom(
	stats *services.SourceStats,
	series *services.SeriesComparison,
) getSourceStatsResponse {
	return getSourceStatsResponse{
		Sources: []sourceStat{
			{
				Source:      sourceUniCat,
				FoundCount:  stats.UniCatFound,
				UniqueCount: stats.UniCatUnique,
				MissedCount: stats.UniCatMissed,
			},
			{
				Source:      sourceHardcover,
				FoundCount:  stats.HardcoverFound,
				UniqueCount: stats.HardcoverUnique,
				MissedCount: stats.HardcoverMissed,
			},
		},
		TotalBooks:       stats.TotalBooks,
		NotFoundAnywhere: stats.NotFoundAnywhere,
		NeverScanned:     stats.NeverScanned,
		Overlaps: []sourceComboStat{
			{Sources: []string{sourceUniCat, sourceHardcover}, Count: stats.Both},
		},
		MissedOverlaps: []sourceComboStat{
			{
				Sources: []string{sourceUniCat, sourceHardcover},
				Count:   stats.BothMissed,
			},
		},
		SeriesComparison: seriesComparison{
			Agree:         len(series.Agree),
			Disagree:      len(series.Disagree),
			HardcoverOnly: len(series.HardcoverOnly),
			WikidataOnly:  len(series.WikidataOnly),
			Unchecked:     series.Unchecked,
		},
	}
}

const (
	sourceUniCat    = "unicat"
	sourceHardcover = "hardcover"
)

func duplicatesFrom(
	groups []services.DuplicateGroup,
	coverBaseURL string,
) findDuplicatesResponse {
	out := make([]duplicateGroup, len(groups))
	for i, g := range groups {
		out[i] = duplicateGroup{
			Entries: userBooksFrom(g.Entries, coverBaseURL),
			Reason:  g.Reason,
		}
	}
	return findDuplicatesResponse{Groups: out}
}

func booksInExactSourcesFrom(
	books []domain.Book,
	coverBaseURL string,
) listBooksInExactSourcesResponse {
	out := make([]book, len(books))
	for i := range books {
		out[i] = *bookFrom(&books[i], coverBaseURL)
	}
	return listBooksInExactSourcesResponse{Books: out}
}

func koboLogEntryFrom(e kobodevices.LogEntry) koboLogEntry {
	return koboLogEntry{
		Time:            e.Time.Format(time.RFC3339),
		Method:          e.Method,
		Path:            e.Path,
		Query:           e.Query,
		RequestBody:     strings.ToValidUTF8(e.RequestBody, "\uFFFD"),
		Status:          e.Status,
		ResponseBody:    strings.ToValidUTF8(e.ResponseBody, "\uFFFD"),
		Notes:           e.Notes,
		RequestHeaders:  validUTF8Map(e.RequestHeaders),
		ResponseHeaders: validUTF8Map(e.ResponseHeaders),
		UpstreamHeaders: validUTF8Map(e.UpstreamHeaders),
	}
}

func validUTF8Map(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = strings.ToValidUTF8(v, "\uFFFD")
	}
	return out
}

func koboDeviceFrom(d domain.KoboDevice) koboDevice {
	lastSeen := ""
	if d.LastSeenAt != nil {
		lastSeen = d.LastSeenAt.Format(time.RFC3339)
	}
	return koboDevice{
		ID:             d.ID,
		Name:           d.Name,
		Serial:         d.Serial,
		CreatedAt:      d.CreatedAt.Format(time.RFC3339),
		LastSeenAt:     lastSeen,
		LoggingEnabled: d.LoggingEnabled,
	}
}

func formatOptionalTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func koboStoreBookFrom(b domain.KoboStoreBookStatus) koboStoreBook {
	out := koboStoreBook{ //nolint:exhaustruct // optional fields set below
		EntitlementID:  b.EntitlementID,
		Title:          b.Title,
		Authors:        sourceStrings(b.Authors),
		ISBN13:         stringPtr(b.ISBN13),
		Owned:          b.Owned != nil && *b.Owned,
		LastOutcome:    string(b.LastOutcome),
		LastReadAt:     formatOptionalTime(b.LastReadAt),
		LastMirroredAt: formatOptionalTime(b.LastMirroredAt),
		UpdatedAt:      b.UpdatedAt.Format(time.RFC3339),
	}
	if b.LastPercent != nil {
		p := *b.LastPercent
		out.LastPercent = &p
	}
	if b.Match != nil {
		out.LibraryBookID = b.Match.BookID.String()
		if b.Match.Book != nil {
			out.LibraryTitle = b.Match.Book.Title
		}
	}
	return out
}
