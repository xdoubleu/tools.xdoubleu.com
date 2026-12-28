package http

import (
	"context"

	"tools.xdoubleu.com/apps/books/api/internal/services"
)

// SourceBook is what a site, or our own catalogue, says about a book.
type SourceBook struct {
	Source string `json:"source"`
	// Tells several finds of one site apart.
	Index       int      `json:"index"`
	Title       string   `json:"title"`
	Authors     []string `json:"authors"               nullable:"false"`
	ISBN13      string   `json:"isbn13,omitempty"`
	CoverURL    string   `json:"coverUrl,omitempty"`
	Description string   `json:"description,omitempty"`
	PageCount   int      `json:"pageCount,omitempty"`
	Series      *Series  `json:"series,omitempty"`
	// The fields that differ from the catalogue.
	Differs []string `json:"differs" nullable:"false"`
}

// Proposal is a book next to what other sites say about it.
type Proposal struct {
	// The ID of the book.
	Book    string       `json:"book"`
	Library SourceBook   `json:"library"`
	Sources []SourceBook `json:"sources" nullable:"false"`
}

func sourceBookFrom(p services.SourceProposal) SourceBook {
	external := externalFrom(p)
	return SourceBook{
		Source: p.Source, Index: p.Index, Title: p.Title,
		Authors: external.Authors, ISBN13: p.ISBN13, CoverURL: p.CoverURL,
		Description: p.Description, PageCount: p.PageCount,
		Series: external.Series, Differs: some(p.Differs),
	}
}

func proposalFrom(p services.ResyncProposal) Proposal {
	return Proposal{
		Book:    p.BookID,
		Library: sourceBookFrom(p.Library),
		Sources: listOf(p.Sources, sourceBookFrom),
	}
}

func (h *Handler) proposals(
	ctx context.Context, _ *struct{},
) (*answers[Proposal], error) {
	return many(ctx, h, proposalFrom)(
		h.services.Catalog.ListResyncProposals(ctx, user(ctx)))
}

type choice struct {
	Path
	Body struct {
		// Empty keeps what the catalogue has.
		Source string `json:"source" maxLength:"50"`
	}
}

func (h *Handler) choose(ctx context.Context, in *choice) (*struct{}, error) {
	return h.done(ctx, h.services.Catalog.ApplyResyncChoice(
		ctx, user(ctx), idOf(in.ID), in.Body.Source))
}

type lookup struct {
	Path
	// Other words to look for than those of the book.
	Title  string `query:"title"  maxLength:"1000"`
	Author string `query:"author" maxLength:"1000"`
}

func (h *Handler) sources(ctx context.Context, in *lookup) (*answer[Proposal], error) {
	return one(ctx, h, proposalFrom)(h.services.Catalog.GetBookSources(
		ctx, user(ctx), idOf(in.ID), in.Title, in.Author))
}

type pick struct {
	Path
	Body struct {
		Source string `json:"source"           maxLength:"50"`
		Index  int    `json:"index,omitempty"                   minimum:"0"`
		// The words it was found with.
		Title  string `json:"title,omitempty"  maxLength:"1000"`
		Author string `json:"author,omitempty" maxLength:"1000"`
	}
}

func (h *Handler) applySource(ctx context.Context, in *pick) (*struct{}, error) {
	return h.done(ctx, h.services.Catalog.ApplyBookSource(
		ctx, user(ctx), idOf(in.ID),
		in.Body.Source, in.Body.Index, in.Body.Title, in.Body.Author))
}

// SourceStat counts what one site knows of the catalogue.
type SourceStat struct {
	Source string `json:"source"`
	Found  int    `json:"found"`
	// Books that only this site knows.
	Unique int `json:"unique"`
	Missed int `json:"missed"`
}

// SeriesStat counts how two sites compare on the series of the visitor's books.
type SeriesStat struct {
	Agree         int `json:"agree"`
	Disagree      int `json:"disagree"`
	HardcoverOnly int `json:"hardcoverOnly"`
	WikidataOnly  int `json:"wikidataOnly"`
	Unchecked     int `json:"unchecked"`
}

// Stats counts what the sites know of the catalogue.
type Stats struct {
	Books      int          `json:"books"`
	Sources    []SourceStat `json:"sources"    nullable:"false"`
	Both       int          `json:"both"`
	MissedBoth int          `json:"missedBoth"`
	Nowhere    int          `json:"nowhere"`
	Unscanned  int          `json:"unscanned"`
	Series     SeriesStat   `json:"series"`
}

func (h *Handler) stats(ctx context.Context, _ *struct{}) (*answer[Stats], error) {
	got, series, err := h.services.Catalog.GetSourceStatsWithSeries(ctx, user(ctx))
	return one(ctx, h, func(s *services.SourceStats) Stats {
		return Stats{
			Books: s.TotalBooks,
			Sources: []SourceStat{
				{
					Source: "unicat", Found: s.UniCatFound,
					Unique: s.UniCatUnique, Missed: s.UniCatMissed,
				},
				{
					Source: "hardcover", Found: s.HardcoverFound,
					Unique: s.HardcoverUnique, Missed: s.HardcoverMissed,
				},
			},
			Both: s.Both, MissedBoth: s.BothMissed,
			Nowhere: s.NotFoundAnywhere, Unscanned: s.NeverScanned,
			Series: SeriesStat{
				Agree: len(series.Agree), Disagree: len(series.Disagree),
				HardcoverOnly: len(series.HardcoverOnly),
				WikidataOnly:  len(series.WikidataOnly),
				Unchecked:     series.Unchecked,
			},
		}
	})(got, err)
}
