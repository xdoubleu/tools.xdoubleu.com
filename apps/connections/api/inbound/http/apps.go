package http

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
)

// ForApps adds what other apps can ask: a token, or to send a message. They can't
// change anything.
func (h *Handler) ForApps(api huma.API) {
	huma.Get(api, "/platform/{site}/token", h.platformToken)
	huma.Get(api, "/people/{userId}/{site}/token", h.personalToken)
	huma.Get(api, "/people/{site}", h.peopleConnected)
	huma.Post(api, "/messages/{topic}", h.message)
	huma.Post(api, "/people/{userId}/mail", h.mail)
	huma.Post(api, "/mail", h.mailAddress)
}

type personPath struct {
	Site   string `path:"site"   maxLength:"20"`
	UserID string `path:"userId"                format:"uuid"`
}

// Token is what an app may use now. It asks again each time and keeps nothing.
type Token struct {
	// For Steam this is the ID of the account.
	Token string `json:"token"`
}

type token struct {
	CacheControl string `header:"Cache-Control"`
	Body         Token
}

func (h *Handler) platformToken(ctx context.Context, in *sitePath) (*token, error) {
	return h.tokenOf(ctx)(domain.PlatformKey(domain.Site(in.Site)))
}

func (h *Handler) personalToken(
	ctx context.Context, in *personPath,
) (*token, error) {
	return h.tokenOf(ctx)(domain.PersonalKey(domain.Site(in.Site), in.UserID))
}

func (h *Handler) tokenOf(
	ctx context.Context,
) func(domain.Key, error) (*token, error) {
	return func(key domain.Key, err error) (*token, error) {
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		// The service put the app's name there, by its key.
		value, err := h.accounts.For(ctx, visitor(ctx).ID, key)
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		return &token{CacheControl: "no-store", Body: Token{Token: value}}, nil
	}
}

type people struct {
	Body []string `nullable:"false"`
}

func (h *Handler) peopleConnected(
	ctx context.Context, in *sitePath,
) (*people, error) {
	found, err := h.accounts.People(
		ctx, visitor(ctx).ID, domain.Site(in.Site),
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &people{Body: found}, nil
}
