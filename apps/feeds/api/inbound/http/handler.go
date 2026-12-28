// Package http serves the API of Feeds.
package http

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/services"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/rest"
)

// fetchTimeout for another site's page stays under the server's write timeout, so
// the visitor always gets an answer.
const fetchTimeout = 7 * time.Second

// Handler serves someone's own feeds and what came in through them.
type Handler struct {
	feeds  *services.FeedService
	email  *services.DailyEmailService
	errors rest.Errors
}

// New returns the handler on the services' rules.
func New(s *services.Services, logger *slog.Logger) *Handler {
	const invalid = http.StatusUnprocessableEntity
	return &Handler{feeds: s.Feeds, email: s.Email, errors: rest.NewErrors(logger,
		rest.Status{Err: services.ErrInvalidFeed, Status: invalid},
		rest.Status{Err: services.ErrNoPostsFound, Status: invalid},
		rest.Status{Err: services.ErrUnsupportedURL, Status: invalid},
		rest.Status{Err: services.ErrEmailFeedHasURL, Status: invalid},
		rest.Status{Err: services.ErrInvalidFilterRule, Status: invalid},
		rest.Status{
			Err:    services.ErrEmailFeedsNotConfigured,
			Status: http.StatusServiceUnavailable,
		},
		rest.Status{Err: services.ErrItemNotFiltered, Status: http.StatusConflict},
		rest.Status{Err: services.ErrAdminRequired, Status: http.StatusForbidden},
	)}
}

// Owned adds the routes, which all act on the visitor's own feeds, except the one
// for admins: the service decides who is one.
func (h *Handler) Owned(api huma.API) {
	huma.Get(api, "/feeds/stream", h.stream)
	huma.Get(api, "/feeds/items", h.items)
	const item = "/feeds/items/{id}"
	huma.Get(api, item, h.article)
	huma.Post(api, item+"/openings", h.opened, noContent)
	huma.Put(api, item+"/read", h.read, noContent)
	huma.Delete(api, item+"/read", h.unread, noContent)
	huma.Put(api, item+"/bookmark", h.bookmark, noContent)
	huma.Delete(api, item+"/bookmark", h.unbookmark, noContent)
	huma.Put(api, item+"/dismissal", h.dismiss, noContent)
	huma.Delete(api, item+"/dismissal", h.undismiss, noContent)
	huma.Post(api, item+"/restore", h.restore, noContent)

	const subscriptions = "/feeds/subscriptions"
	huma.Get(api, subscriptions, h.subscriptions)
	huma.Post(api, subscriptions, h.subscribe, created)
	huma.Get(api, "/feeds/stats", h.stats)
	huma.Put(api, subscriptions+"/{id}", h.change, noContent)
	huma.Delete(api, subscriptions+"/{id}", h.unsubscribe, noContent)
	huma.Post(api, subscriptions+"/{id}/refresh", h.refresh, accepted)
	huma.Get(api, "/feeds/unhealthy", h.unhealthy)

	huma.Get(api, "/feeds/rules", h.rules)
	huma.Post(api, "/feeds/rules", h.addRule, created)
	huma.Delete(api, "/feeds/rules/{id}", h.removeRule, noContent)

	huma.Get(api, "/feeds/suggestions/rules", h.suggestedRules)
	huma.Delete(api, "/feeds/suggestions/rules", h.dismissRule, noContent)
	huma.Get(api, "/feeds/suggestions/drops", h.suggestedDrops)
	huma.Delete(api, "/feeds/suggestions/drops/{id}", h.dismissDrop, noContent)

	huma.Get(api, "/feeds/settings", h.settings)
	huma.Put(api, "/feeds/settings", h.saveSettings, noContent)
}

type answer[T any] struct{ Body T }

type answers[T any] struct {
	Body []T `nullable:"false"`
}

func created(op *huma.Operation)   { op.DefaultStatus = http.StatusCreated }
func accepted(op *huma.Operation)  { op.DefaultStatus = http.StatusAccepted }
func noContent(op *huma.Operation) { op.DefaultStatus = http.StatusNoContent }

func user(ctx context.Context) *shareddomain.User {
	return contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
}

// visitor is who sent the request; the gate lets nobody through without.
func visitor(ctx context.Context) string { return user(ctx).ID }

// Path is the address of one thing.
type Path struct {
	ID string `path:"id"`
}

// idOf reads an ID from a request. One that is none finds nothing, like any other
// unknown ID.
func idOf(raw string) uuid.UUID {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil
	}
	return id
}

// feedOf reads the feed a request is about; nil means all of them.
func feedOf(raw string) *uuid.UUID {
	if raw == "" {
		return nil
	}
	id := idOf(raw)
	return &id
}

// done answers a change with nothing, or with what went wrong.
func (h *Handler) done(ctx context.Context, err error) (*struct{}, error) {
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}

// many answers with a list, or with what went wrong.
func many[In, Out any](
	ctx context.Context, h *Handler, convert func(In) Out,
) func([]In, error) (*answers[Out], error) {
	return func(got []In, err error) (*answers[Out], error) {
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		return &answers[Out]{Body: listOf(got, convert)}, nil
	}
}
