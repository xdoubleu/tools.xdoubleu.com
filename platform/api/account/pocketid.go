package account

import (
	"context"
	"errors"
	"net/http"

	"connectrpc.com/connect/v2"

	authv1 "tools.xdoubleu.com/gen/auth/v1"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
)

var errPocketIDOff = errors.New("signing in with Pocket ID is off")

// LinkFlow starts linking a Pocket ID account.
type LinkFlow interface {
	BeginLink(ctx context.Context, userID string) (string, *http.Cookie, error)
}

// LinkStore reads and removes the link of a user.
type LinkStore interface {
	UsernameOf(ctx context.Context, userID string) (string, error)
	Unlink(ctx context.Context, userID string) error
}

// PocketID is what the account settings need to link Pocket ID.
type PocketID struct {
	Flow  LinkFlow
	Links LinkStore
}

func (h *authConnectHandler) GetPocketIDLink(
	ctx context.Context,
	_ *authv1.GetPocketIDLinkRequest,
) (*authv1.GetPocketIDLinkResponse, error) {
	userID, err := h.pocketIDUser(ctx, h.app.Auth.SessionUserID)
	if err != nil {
		return nil, err
	}
	username, err := h.app.PocketID.Links.UsernameOf(ctx, userID)
	if errors.Is(err, pocketid.ErrNotLinked) {
		return &authv1.GetPocketIDLinkResponse{Linked: false, Username: ""}, nil
	}
	if err != nil {
		return nil, passkeyError(err)
	}
	return &authv1.GetPocketIDLinkResponse{Linked: true, Username: username}, nil
}

func (h *authConnectHandler) BeginPocketIDLink(
	ctx context.Context,
	_ *authv1.BeginPocketIDLinkRequest,
) (*authv1.BeginPocketIDLinkResponse, error) {
	userID, err := h.pocketIDUser(ctx, h.app.Auth.RecentSessionUserID)
	if err != nil {
		return nil, err
	}
	url, cookie, err := h.app.PocketID.Flow.BeginLink(ctx, userID)
	if err != nil {
		return nil, connect.NewError(
			connect.CodeUnavailable, "Pocket ID can't be reached",
		).WithCause(err)
	}
	info, _ := connect.CallInfoForServerContext(ctx)
	info.ResponseHeader().Add("Set-Cookie", cookie.String())
	return &authv1.BeginPocketIDLinkResponse{Url: url}, nil
}

func (h *authConnectHandler) UnlinkPocketID(
	ctx context.Context,
	_ *authv1.UnlinkPocketIDRequest,
) (*authv1.UnlinkPocketIDResponse, error) {
	userID, err := h.pocketIDUser(ctx, h.app.Auth.RecentSessionUserID)
	if err != nil {
		return nil, err
	}
	if err = h.app.PocketID.Links.Unlink(ctx, userID); err != nil {
		return nil, passkeyError(err)
	}
	return &authv1.UnlinkPocketIDResponse{}, nil
}

// pocketIDUser resolves the signed-in person with resolve.
func (h *authConnectHandler) pocketIDUser(
	ctx context.Context,
	resolve func(ctx context.Context, accessToken string) (string, error),
) (string, error) {
	if h.app.PocketID == nil {
		return "", passkeyError(errPocketIDOff)
	}
	token, err := h.accessTokenOf(ctx)
	if err != nil {
		return "", err
	}
	userID, err := resolve(ctx, token)
	if err != nil {
		return "", passkeyError(err)
	}
	return userID, nil
}
