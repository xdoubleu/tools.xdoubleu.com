package games

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	iapp "tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/consumption"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/rest"
)

// RoutesForApps adds what other apps, such as Taste, may ask Games.
func (a *Games) RoutesForApps(r *gate.Router) {
	a.apps(rest.New("Games").On(r.SignedIn("an app that needs Games")))
}

func (a *Games) apps(api huma.API) {
	huma.Get(api, "/people/{userId}/consumption", a.appConsumption)
	huma.Get(api, "/people/{userId}/backlog", a.appBacklog)
	huma.Get(api, "/people/{userId}/games/find", a.appFindGame)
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

func (a *Games) appConsumption(
	ctx context.Context, in *appPerson,
) (*appItems[consumption.Event], error) {
	events, err := a.ListConsumption(ctx, in.UserID)
	if err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	return &appItems[consumption.Event]{Body: appList(events)}, nil
}

func (a *Games) appBacklog(
	ctx context.Context, in *appPerson,
) (*appItems[consumption.BacklogItem], error) {
	items, err := a.ListBacklog(ctx, in.UserID)
	if err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	return &appItems[consumption.BacklogItem]{Body: appList(items)}, nil
}

type appFindGame struct {
	UserID string `path:"userId"`

	Title string `query:"title" required:"true" maxLength:"500"`
}

type appMatch struct {
	Body *consumption.CatalogMatch
}

func (a *Games) appFindGame(
	ctx context.Context, in *appFindGame,
) (*appMatch, error) {
	match, err := a.FindGame(ctx, in.UserID, in.Title)
	if err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	if match == nil {
		return nil, nil //nolint:nilnil // no match is no content
	}
	return &appMatch{Body: match}, nil
}
