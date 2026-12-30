package feeds

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	iapp "tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/consumption"
)

func (a *Feeds) apps(api huma.API) {
	huma.Get(api, "/people/{userId}/consumption", a.appConsumption)
	huma.Get(api, "/people/{userId}/feeds/find", a.appFindSource)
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

func appAnswer(ctx context.Context, logger *slog.Logger, err error) error {
	var own *iapp.HTTPError
	if errors.As(err, &own) {
		return huma.NewError(own.Status, own.Message)
	}
	logger.ErrorContext(ctx, "request failed", slog.Any("error", err))
	return huma.NewError(http.StatusInternalServerError, "internal error")
}

func (a *Feeds) appConsumption(
	ctx context.Context, in *appPerson,
) (*appItems[consumption.Event], error) {
	events, err := a.ListConsumption(ctx, in.UserID)
	if err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	return &appItems[consumption.Event]{Body: appList(events)}, nil
}

type appFindSource struct {
	UserID string `path:"userId"`

	Title string `query:"title" maxLength:"500"`
	URL   string `query:"url"   maxLength:"2000" required:"true"`
}

type appMatch struct {
	Body *consumption.CatalogMatch
}

func (a *Feeds) appFindSource(
	ctx context.Context, in *appFindSource,
) (*appMatch, error) {
	match, err := a.FindSource(ctx, in.UserID, in.Title, in.URL)
	if err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	if match == nil {
		return nil, nil //nolint:nilnil // no match is no content
	}
	return &appMatch{Body: match}, nil
}
