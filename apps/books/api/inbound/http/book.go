package http

import (
	"context"
	"strconv"
	"time"

	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/platform/api/communication/httptools"
)

func (h *Handler) remove(ctx context.Context, in *Path) (*struct{}, error) {
	return h.done(ctx, h.services.Library.RemoveBook(ctx, visitor(ctx), idOf(in.ID)))
}

type status struct {
	Path
	Body struct {
		// to-read, currently-reading, read, dropped or a shelf of someone's own.
		Status    string `json:"status"           maxLength:"200" minLength:"1"`
		Favourite bool   `json:"favourite"`
		Rating    int    `json:"rating,omitempty" maximum:"5"     minimum:"0"`
	}
}

func (h *Handler) setStatus(ctx context.Context, in *status) (*struct{}, error) {
	return h.done(ctx, h.services.Library.SetStatus(
		ctx, visitor(ctx), idOf(in.ID), services.StatusUpdate{
			Status:    in.Body.Status,
			Favourite: in.Body.Favourite,
			Rating:    strconv.Itoa(in.Body.Rating),
		},
	))
}

type finished struct {
	Path
	Body struct {
		// The days someone finished it, for who reads it more than once.
		Days []string `json:"days" format:"date" maxItems:"100" nullable:"false"`
	}
}

func (h *Handler) setFinished(ctx context.Context, in *finished) (*struct{}, error) {
	days := make([]time.Time, 0, len(in.Body.Days))
	for _, raw := range in.Body.Days {
		// The description already refuses what is no date.
		if day, err := time.Parse(time.DateOnly, raw); err == nil {
			days = append(days, day)
		}
	}
	return h.done(ctx, h.services.Library.SetFinishedAt(
		ctx, visitor(ctx), idOf(in.ID), days,
	))
}

type progress struct {
	Path
	Body struct {
		Mode string `json:"mode" enum:"pages,percent"`

		Page    int `json:"page,omitempty"    maximum:"100000" minimum:"0"`
		Percent int `json:"percent,omitempty" maximum:"100"    minimum:"0"`
	}
}

func (h *Handler) setProgress(ctx context.Context, in *progress) (*struct{}, error) {
	return h.done(ctx, h.services.Library.UpdateProgress(
		ctx, visitor(ctx), idOf(in.ID), services.ProgressUpdate{
			Mode:    in.Body.Mode,
			Page:    in.Body.Page,
			Percent: in.Body.Percent,
			ReadAt:  time.Now(),
		},
	))
}

type bookTag struct {
	Path
	Named
}

func (h *Handler) tag(ctx context.Context, in *bookTag) (*struct{}, error) {
	return h.setTag(ctx, in, true)
}

func (h *Handler) untag(ctx context.Context, in *bookTag) (*struct{}, error) {
	return h.setTag(ctx, in, false)
}

func (h *Handler) setTag(
	ctx context.Context, in *bookTag, on bool,
) (*struct{}, error) {
	return h.done(ctx, h.services.Books.SetTag(
		ctx, visitor(ctx), idOf(in.ID), in.Name, on,
	))
}

// Content is the text of an article.
type Content struct {
	// As the site had it: clean it before showing it.
	HTML string `json:"html"`
}

func (h *Handler) content(ctx context.Context, in *Path) (*answer[Content], error) {
	return one(ctx, h, func(html string) Content { return Content{HTML: html} })(
		h.services.Library.BookContent(ctx, visitor(ctx), idOf(in.ID)))
}

// File is where to get the file of a book.
type File struct {
	// Works for a short while, for anyone who has it.
	URL       string    `json:"url"`
	Format    string    `json:"format"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type wantedFile struct {
	Path
	// The PDF or EPUB there is, without one.
	Format string `query:"format" enum:"pdf,epub,kepub"`
}

func (h *Handler) file(ctx context.Context, in *wantedFile) (*answer[File], error) {
	return one(ctx, h, func(f *services.GetBookFileResult) File {
		return File{URL: f.URL, Format: f.Format, ExpiresAt: f.ExpiresAt}
	})(h.services.Books.GetBookFile(ctx, visitor(ctx), idOf(in.ID), in.Format))
}

type newUpload struct {
	Body struct {
		Filename    string `json:"filename"           maxLength:"500"`
		ContentType string `json:"contentType"        maxLength:"200"`
		Size        int64  `json:"size"               minimum:"1"`
		// Of the whole file, as SHA-256 in hex.
		Checksum string `json:"checksum,omitempty" maxLength:"64"`
	}
}

// Upload is where to put a file.
type Upload struct {
	ID  string `json:"id,omitempty"`
	URL string `json:"url,omitempty"`
	// The visitor has this file: it needs no sending, only finishing.
	AlreadyThere bool `json:"alreadyThere"`
}

func (h *Handler) upload(ctx context.Context, in *newUpload) (*answer[Upload], error) {
	id, url, there, err := h.services.Books.CreateUpload(ctx, visitor(ctx),
		in.Body.Filename, in.Body.ContentType, in.Body.Size, in.Body.Checksum)
	return one(ctx, h, func(id string) Upload {
		return Upload{ID: id, URL: url, AlreadyThere: there}
	})(id, err)
}

type finishedUpload struct {
	Body struct {
		ID          string `json:"id,omitempty"       maxLength:"500"`
		Filename    string `json:"filename"           maxLength:"500"`
		ContentType string `json:"contentType"        maxLength:"200"`
		Checksum    string `json:"checksum,omitempty" maxLength:"64"`
		// For a file that doesn't say what book it is.
		Title  string `json:"title,omitempty"  maxLength:"1000"`
		Author string `json:"author,omitempty" maxLength:"1000"`
	}
}

// Uploaded is the book a file turned out to be.
type Uploaded struct {
	Entry  string `json:"entry"`
	Title  string `json:"title"`
	Format string `json:"format"`
	// The book was in the library before.
	Known bool `json:"known"`
}

// uploaded goes on when the visitor leaves, so that no upload stays half finished.
func (h *Handler) uploaded(
	ctx context.Context, in *finishedUpload,
) (*answer[Uploaded], error) {
	detached, cancel := httptools.Detach(ctx)
	defer cancel()
	return one(ctx, h, func(r *services.UploadFileResult) Uploaded {
		return Uploaded{
			Entry:  r.UserBook.ID.String(),
			Title:  r.UserBook.Book.Title,
			Format: r.BookFile.Format,
			Known:  r.MatchedExisting,
		}
	})(h.services.Books.FinalizeUpload(detached, visitor(ctx),
		in.Body.ID, in.Body.Filename, in.Body.ContentType, in.Body.Checksum,
		in.Body.Title, in.Body.Author,
	))
}
