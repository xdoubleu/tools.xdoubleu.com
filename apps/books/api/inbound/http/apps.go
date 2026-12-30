package http

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/services"
)

// ForApps adds what other apps that need Books may ask on someone's behalf.
func (h *Handler) ForApps(api huma.API) {
	huma.Get(api, "/books/people/{userId}/library/{bookId}", h.appLibraryBook)
	huma.Post(api, "/books/people/{userId}/library", h.appEnsureLibraryBook)
	huma.Get(api, "/books/people/{userId}/library/search", h.appSearchLibrary)
}

type appBookPath struct {
	UserID string `path:"userId"`
	BookID string `path:"bookId" format:"uuid"`
}

type appSearchQuery struct {
	UserID string `path:"userId"`
	Query  string `              query:"query" maxLength:"200"`
}

type appBook struct {
	Title           string `json:"title"`
	Status          string `json:"status"`
	ProgressPercent int    `json:"progressPercent"`
	CoverURL        string `json:"coverUrl"`
}

type appChoice struct {
	ID    uuid.UUID `json:"id"    format:"uuid"`
	Title string    `json:"title"`
}

func (h *Handler) appLibraryBook(
	ctx context.Context, in *appBookPath,
) (*answer[appBook], error) {
	id, err := uuid.Parse(in.BookID)
	if err != nil {
		return nil, h.errors.Answer(ctx, services.ErrExternalNotFound)
	}
	ub, err := h.services.Books.GetUserBook(ctx, in.UserID, id)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	title := ""
	if ub.Book != nil {
		title = ub.Book.Title
	}
	return &answer[appBook]{Body: appBook{
		Title: title, Status: ub.Status,
		ProgressPercent: ub.DisplayProgressPercent(), CoverURL: "",
	}}, nil
}

type appEnsureBody struct {
	Provider   string `json:"provider"`
	ProviderID string `json:"providerId"`
	Shelf      string `json:"shelf"`
}

type appEnsureInput struct {
	UserID string `path:"userId"`

	Body appEnsureBody
}

type appCreated struct {
	ID uuid.UUID `json:"id" format:"uuid"`
}

func (h *Handler) appEnsureLibraryBook(
	ctx context.Context, in *appEnsureInput,
) (*answer[appCreated], error) {
	ext, err := h.services.Books.GetExternal(ctx, in.Body.Provider, in.Body.ProviderID)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	ub, err := h.services.Books.AddToLibraryIfAbsent(
		ctx, in.UserID, *ext, in.Body.Shelf,
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[appCreated]{Body: appCreated{ID: ub.BookID}}, nil
}

func (h *Handler) appSearchLibrary(
	ctx context.Context, in *appSearchQuery,
) (*answers[appChoice], error) {
	const searchLimit = 20
	found, _, err := h.services.Books.SearchLibrary(
		ctx, in.UserID, in.Query, searchLimit, 0)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	out := make([]appChoice, 0, len(found))
	for _, ub := range found {
		title := ""
		if ub.Book != nil {
			title = ub.Book.Title
		}
		out = append(out, appChoice{ID: ub.BookID, Title: title})
	}
	return &answers[appChoice]{Body: out}, nil
}
