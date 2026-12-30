package books

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	iapp "tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/consumption"
)

func (a *Books) apps(api huma.API) {
	huma.Get(api, "/people/{userId}/consumption", a.appConsumption)
	huma.Get(api, "/people/{userId}/backlog", a.appBacklog)
	huma.Get(api, "/people/{userId}/books/find", a.appFindBook)
	huma.Put(api, "/people/{userId}/books/want", a.appWantBook, appNoContent)
	huma.Put(api, "/people/{userId}/books/seen", a.appSeenBook, appNoContent)
}

type appPerson struct {
	UserID string `path:"userId"`
}

type appItems[T any] struct {
	Body []T `nullable:"false"`
}

func appList[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}

func appNoContent(op *huma.Operation) { op.DefaultStatus = http.StatusNoContent }

func appAnswer(ctx context.Context, logger *slog.Logger, err error) error {
	var own *iapp.HTTPError
	if errors.As(err, &own) {
		return huma.NewError(own.Status, own.Message)
	}
	logger.ErrorContext(ctx, "request failed", slog.Any("error", err))
	return huma.NewError(http.StatusInternalServerError, "internal error")
}

func (a *Books) appConsumption(
	ctx context.Context, in *appPerson,
) (*appItems[consumption.Event], error) {
	events, err := a.ListConsumption(ctx, in.UserID)
	if err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	return &appItems[consumption.Event]{Body: appList(events)}, nil
}

func (a *Books) appBacklog(
	ctx context.Context, in *appPerson,
) (*appItems[consumption.BacklogItem], error) {
	items, err := a.ListBacklog(ctx, in.UserID)
	if err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	return &appItems[consumption.BacklogItem]{Body: appList(items)}, nil
}

type appFindBook struct {
	UserID string `path:"userId"`

	Title  string `query:"title"  required:"true" maxLength:"500"`
	Author string `query:"author"                 maxLength:"500"`
}

type appMatch struct {
	Body *consumption.CatalogMatch
}

func (a *Books) appFindBook(
	ctx context.Context, in *appFindBook,
) (*appMatch, error) {
	match, err := a.FindBook(ctx, in.UserID, in.Title, in.Author)
	if err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	if match == nil {
		return nil, nil //nolint:nilnil // no match is no content
	}
	return &appMatch{Body: match}, nil
}

type appWantBook struct {
	UserID string `path:"userId"`

	Body struct {
		Ref string `json:"ref" required:"true"`
	}
}

func (a *Books) appWantBook(
	ctx context.Context, in *appWantBook,
) (*struct{}, error) {
	if err := a.WantBook(ctx, in.UserID, in.Body.Ref); err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	return nil, nil //nolint:nilnil // no content
}

type appSeenBook struct {
	UserID string `path:"userId"`

	Body struct {
		Ref         string `json:"ref"          required:"true"`
		Rating      int    `json:"rating"`
		UnknownDate bool   `json:"unknownDate"`
	}
}

func (a *Books) appSeenBook(
	ctx context.Context, in *appSeenBook,
) (*struct{}, error) {
	seen := consumption.Seen{
		Rating: in.Body.Rating, UnknownDate: in.Body.UnknownDate,
	}
	if err := a.MarkBookSeen(ctx, in.UserID, in.Body.Ref, seen); err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	return nil, nil //nolint:nilnil // no content
}
