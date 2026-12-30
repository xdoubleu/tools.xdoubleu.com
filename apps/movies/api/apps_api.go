package movies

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

// RoutesForApps adds what other apps, such as Taste, may ask Movies.
func (a *Movies) RoutesForApps(r *gate.Router) {
	a.apps(rest.New("Movies").On(r.SignedIn("an app that needs Movies")))
}

func (a *Movies) apps(api huma.API) {
	huma.Get(api, "/people/{userId}/consumption", a.appConsumption)
	huma.Get(api, "/people/{userId}/backlog", a.appBacklog)
	huma.Get(api, "/people/{userId}/movies/find", a.appFindTitle)
	huma.Put(api, "/people/{userId}/movies/want", a.appWantTitle, appNoContent)
	huma.Put(api, "/people/{userId}/movies/seen", a.appSeenTitle, appNoContent)
	huma.Get(api, "/movies/shared-subjects", a.appSharedSubjects)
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

func (a *Movies) appConsumption(
	ctx context.Context, in *appPerson,
) (*appItems[consumption.Event], error) {
	events, err := a.ListConsumption(ctx, in.UserID)
	if err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	return &appItems[consumption.Event]{Body: appList(events)}, nil
}

func (a *Movies) appBacklog(
	ctx context.Context, in *appPerson,
) (*appItems[consumption.BacklogItem], error) {
	items, err := a.ListBacklog(ctx, in.UserID)
	if err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	return &appItems[consumption.BacklogItem]{Body: appList(items)}, nil
}

func (a *Movies) appSharedSubjects(
	ctx context.Context, _ *struct{},
) (*appItems[string], error) {
	subjects, err := a.ListSharedSubjects(ctx)
	if err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	return &appItems[string]{Body: appList(subjects)}, nil
}

type appFindTitle struct {
	UserID string `path:"userId"`

	MediaType string `query:"mediaType" required:"true" enum:"movie,series"`
	Title     string `query:"title"     required:"true"                     maxLength:"500"` //nolint:lll
	Year      int    `query:"year"`
}

type appMatch struct {
	Body *consumption.CatalogMatch
}

func (a *Movies) appFindTitle(
	ctx context.Context, in *appFindTitle,
) (*appMatch, error) {
	match, err := a.FindTitle(ctx, in.UserID, in.MediaType, in.Title, in.Year)
	if err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	if match == nil {
		return nil, nil //nolint:nilnil // no match is no content
	}
	return &appMatch{Body: match}, nil
}

type appWantTitle struct {
	UserID string `path:"userId"`

	Body struct {
		Ref string `json:"ref" required:"true"`
	}
}

func (a *Movies) appWantTitle(
	ctx context.Context, in *appWantTitle,
) (*struct{}, error) {
	if err := a.WantTitle(ctx, in.UserID, in.Body.Ref); err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	return nil, nil //nolint:nilnil // no content
}

type appSeenTitle struct {
	UserID string `path:"userId"`

	Body struct {
		Ref         string `json:"ref"          required:"true"`
		Rating      int    `json:"rating"`
		UnknownDate bool   `json:"unknownDate"`
	}
}

func (a *Movies) appSeenTitle(
	ctx context.Context, in *appSeenTitle,
) (*struct{}, error) {
	seen := consumption.Seen{
		Rating: in.Body.Rating, UnknownDate: in.Body.UnknownDate,
	}
	if err := a.MarkTitleSeen(ctx, in.UserID, in.Body.Ref, seen); err != nil {
		return nil, appAnswer(ctx, a.Logger, err)
	}
	return nil, nil //nolint:nilnil // no content
}
