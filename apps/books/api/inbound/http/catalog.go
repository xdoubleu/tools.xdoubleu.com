package http

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/database"
)

// Metadata is what an admin can correct about a book.
type Metadata struct {
	Title string `json:"title" maxLength:"1000" minLength:"1"`

	Authors []string `json:"authors" maxItems:"100" nullable:"false"`

	ISBN13      string  `json:"isbn13,omitempty"      maxLength:"20"`
	Description string  `json:"description,omitempty" maxLength:"50000"`
	PageCount   int     `json:"pageCount,omitempty"                     minimum:"0"`
	Series      *Series `json:"series,omitempty"`
}

func (m Metadata) book() *domain.Book {
	book := &domain.Book{ //nolint:exhaustruct // the rest isn't for people to change
		Title: m.Title, Authors: m.Authors, Series: seriesOf(m.Series),
	}
	if m.ISBN13 != "" {
		book.ISBN13 = &m.ISBN13
	}
	if m.Description != "" {
		book.Description = &m.Description
	}
	if m.PageCount != 0 {
		book.PageCount = &m.PageCount
	}
	return book
}

type edited struct {
	Path
	Body struct {
		Metadata
		// Another cover; without it the cover stays.
		CoverURL string `json:"coverUrl,omitempty" maxLength:"2000"`
	}
}

func (h *Handler) edit(ctx context.Context, in *edited) (*struct{}, error) {
	_, err := h.services.Catalog.UpdateBook(
		ctx, user(ctx), idOf(in.ID), in.Body.book(), in.Body.CoverURL,
	)
	if errors.Is(err, database.ErrResourceConflict) {
		return nil, huma.NewError(http.StatusConflict,
			"ISBN is already assigned to another book")
	}
	return h.done(ctx, err)
}

type inSources struct {
	// Books that exactly these sites know.
	Sources []string `query:"sources" maxItems:"5" required:"true"`
}

func (h *Handler) catalogBooks(
	ctx context.Context, in *inSources,
) (*answers[CatalogBook], error) {
	return many(ctx, h, catalogBookFrom)(h.services.Catalog.ListBooksInExactSources(
		ctx, user(ctx), in.Sources))
}

// Duplicate is a group of books that are probably the same one.
type Duplicate struct {
	// isbn13, or title+author.
	Reason string `json:"reason"`
	Books  []Book `json:"books"  nullable:"false"`
}

func (h *Handler) duplicates(
	ctx context.Context, _ *struct{},
) (*answers[Duplicate], error) {
	return many(ctx, h, func(g services.DuplicateGroup) Duplicate {
		return Duplicate{Reason: g.Reason, Books: listOf(g.Entries, bookFrom)}
	})(h.services.Catalog.FindDuplicates(ctx, user(ctx)))
}

type merge struct {
	Body struct {
		Winner string `json:"winner" format:"uuid"`

		Losers []string `json:"losers" format:"uuid" minItems:"1" nullable:"false"`

		// What the merged book says; without it, the winner's stays.
		Metadata *Metadata `json:"metadata,omitempty"`
		// The book whose cover it gets.
		CoverFrom string `json:"coverFrom,omitempty" format:"uuid"`
		Status    string `json:"status,omitempty"    maxLength:"200"`
	}
}

// Merged counts the files that were there twice.
type Merged struct {
	DeletedFiles uint32 `json:"deletedFiles"`
}

func (h *Handler) merge(ctx context.Context, in *merge) (*answer[Merged], error) {
	request := services.MergeRequest{
		Winner:   idOf(in.Body.Winner),
		Losers:   listOf(in.Body.Losers, idOf),
		Metadata: nil, CoverSource: nil, Status: nil,
	}
	if in.Body.Metadata != nil {
		request.Metadata = in.Body.Metadata.book()
	}
	if from := idOf(in.Body.CoverFrom); from != uuid.Nil {
		request.CoverSource = &from
	}
	if in.Body.Status != "" {
		request.Status = &in.Body.Status
	}
	return one(
		ctx,
		h,
		func(files uint32) Merged { return Merged{DeletedFiles: files} },
	)(
		h.services.Catalog.MergeBooks(ctx, user(ctx), request),
	)
}

// ScanState is the state of the scan that compares the catalogue with other sites.
type ScanState struct {
	Running   bool       `json:"running"`
	LastRun   *time.Time `json:"lastRun,omitempty"`
	Processed *int       `json:"processed,omitempty"`
	Total     *int       `json:"total,omitempty"`
}

func (h *Handler) scanState(
	_ context.Context, _ *struct{},
) (*answer[ScanState], error) {
	return &answer[ScanState]{Body: h.scan()}, nil
}

type newScan struct {
	Body struct {
		// Also looks up the books that were looked up before.
		Everything bool `json:"everything"`
	}
}

func (h *Handler) startScan(ctx context.Context, in *newScan) (*struct{}, error) {
	return h.done(ctx, h.services.Catalog.StartResync(user(ctx), in.Body.Everything))
}

func (h *Handler) stopScan(ctx context.Context, _ *struct{}) (*struct{}, error) {
	return h.done(ctx, h.services.Catalog.CancelResync(user(ctx)))
}

func (h *Handler) startStorageScan(
	ctx context.Context, _ *struct{},
) (*struct{}, error) {
	return h.done(ctx, h.services.Catalog.StartStorageScan(user(ctx)))
}
