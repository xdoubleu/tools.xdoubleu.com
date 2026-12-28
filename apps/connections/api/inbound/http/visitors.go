// Package http serves the API of Connections: to visitors, who connect and
// disconnect, and to the apps that use a connection.
package http

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/apps/connections/api/internal/services"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/rest"
)

// Handler answers for the accounts and the messages.
type Handler struct {
	accounts      *services.Accounts
	notifications *services.Notifications
	errors        rest.Errors
}

// New returns the handler on the rules.
func New(
	accounts *services.Accounts, notifications *services.Notifications,
	logger *slog.Logger,
) *Handler {
	errors := rest.NewErrors(logger,
		rest.Status{Err: domain.ErrUnknown, Status: http.StatusNotFound},
		rest.Status{Err: domain.ErrNotConnected, Status: http.StatusNotFound},
		rest.Status{Err: domain.ErrNotAllowed, Status: http.StatusForbidden},
		rest.Status{Err: domain.ErrNotSetUp, Status: http.StatusConflict},
		rest.Status{Err: domain.ErrSignIn, Status: http.StatusUnprocessableEntity},
		rest.Status{Err: domain.ErrUnavailable, Status: http.StatusServiceUnavailable},
		rest.Status{Err: domain.ErrNoTopic, Status: http.StatusNotFound},
		rest.Status{Err: domain.ErrNoMail, Status: http.StatusNotFound},
		rest.Status{Err: domain.ErrMaySend, Status: http.StatusForbidden},
		rest.Status{Err: domain.ErrNoChannel, Status: http.StatusConflict},
		rest.Status{Err: domain.ErrNotInvited, Status: http.StatusConflict},
	)
	return &Handler{accounts: accounts, notifications: notifications, errors: errors}
}

// Personal adds the visitor's own connections.
func (h *Handler) Personal(api huma.API) {
	huma.Get(api, "/personal", h.personal)
	h.change(api, "/personal/{site}", func(
		user shareddomain.User, site domain.Site,
	) (domain.Key, error) {
		key, err := domain.PersonalKey(site, user.ID)
		if err == nil && !services.MayConnect(site, user.AppAccess) {
			err = domain.ErrNotAllowed
		}
		return key, err
	})
}

// Platform adds the connections of the whole platform. Only for admins.
func (h *Handler) Platform(api huma.API) {
	huma.Get(api, "/platform", h.platform)
	h.change(api, "/platform/{site}", func(
		_ shareddomain.User, site domain.Site,
	) (domain.Key, error) {
		return domain.PlatformKey(site)
	})
}

func visitor(ctx context.Context) shareddomain.User {
	return *contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
}

// Connection is an account at another service. It holds nothing secret.
type Connection struct {
	Site string `json:"site"`
	// Whether one can sign in there: an admin first has to register us.
	SetUp       bool       `json:"setUp"`
	ConnectedAt *time.Time `json:"connectedAt,omitempty"`
}

type connections struct {
	Body []Connection `nullable:"false"`
}

func (h *Handler) personal(ctx context.Context, _ *struct{}) (*connections, error) {
	user := visitor(ctx)
	return h.shown(ctx)(h.accounts.Personal(ctx, user.ID, user.AppAccess))
}

func (h *Handler) platform(ctx context.Context, _ *struct{}) (*connections, error) {
	return h.shown(ctx)(h.accounts.Platform(ctx))
}

func (h *Handler) shown(
	ctx context.Context,
) func([]services.Connection, error) (*connections, error) {
	return func(found []services.Connection, err error) (*connections, error) {
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		body := make([]Connection, 0, len(found))
		for _, c := range found {
			body = append(body, Connection{
				Site: string(c.Site), SetUp: c.SetUp, ConnectedAt: c.ConnectedAt,
			})
		}
		return &connections{Body: body}, nil
	}
}

type sitePath struct {
	Site string `path:"site" maxLength:"20"`
}

// SignIn is where to go to give permission.
type SignIn struct {
	URL string `json:"url"`
}

type signIn struct{ Body SignIn }

// Answer is what the other service sent along when the visitor came back.
type Answer struct {
	Query string `json:"query" maxLength:"8192"`
}

type finish struct {
	Site string `path:"site" maxLength:"20"`
	Body Answer
}

// Disconnected says how it went at the other service.
type Disconnected struct {
	// If not, only the person can still end it there.
	Cancelled bool `json:"cancelled"`
}

type disconnected struct{ Body Disconnected }

// change adds what one can do with one connection. keyOf decides whose it is,
// and refuses.
func (h *Handler) change(
	api huma.API, path string,
	keyOf func(shareddomain.User, domain.Site) (domain.Key, error),
) {
	huma.Post(api, path+"/sign-in", func(
		ctx context.Context, in *sitePath,
	) (*signIn, error) {
		user := visitor(ctx)
		key, err := keyOf(user, domain.Site(in.Site))
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		address, err := h.accounts.Start(key, user.ID)
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		return &signIn{Body: SignIn{URL: address}}, nil
	})
	huma.Put(api, path, func(ctx context.Context, in *finish) (*struct{}, error) {
		user := visitor(ctx)
		key, err := keyOf(user, domain.Site(in.Site))
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		answer, err := url.ParseQuery(in.Body.Query)
		if err != nil {
			return nil, h.errors.Answer(ctx, domain.ErrSignIn)
		}
		if err = h.accounts.Finish(ctx, key, user.ID, answer); err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		return nil, nil //nolint:nilnil // no content
	})
	huma.Delete(api, path, func(
		ctx context.Context, in *sitePath,
	) (*disconnected, error) {
		key, err := keyOf(visitor(ctx), domain.Site(in.Site))
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		cancelled, err := h.accounts.Disconnect(ctx, key)
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		return &disconnected{Body: Disconnected{Cancelled: cancelled}}, nil
	}, func(op *huma.Operation) { op.DefaultStatus = http.StatusOK })
}
