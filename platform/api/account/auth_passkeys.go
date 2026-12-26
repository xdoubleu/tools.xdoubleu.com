package account

import (
	"context"
	"errors"
	"net/http"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	authv1 "tools.xdoubleu.com/gen/auth/v1"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/middleware"
)

// passkeyErrorCode adds the passkey rejections to AuthErrorCode's mapping. A
// stale sign-in is FailedPrecondition so the client can send the user to
// reauthenticate.
func passkeyErrorCode(err error) connect.Code {
	switch {
	case errors.Is(err, auth.ErrRecentSignInRequired):
		return connect.CodeFailedPrecondition
	case errors.Is(err, auth.ErrPasskeyInvalid),
		errors.Is(err, auth.ErrLastPasskey),
		errors.Is(err, auth.ErrPasskeyRequired),
		errors.Is(err, auth.ErrNoPassword):
		return connect.CodeInvalidArgument
	case errors.Is(err, auth.ErrPasskeyNotFound):
		return connect.CodeNotFound
	case errors.Is(err, auth.ErrPasskeysUnavailable),
		errors.Is(err, errPocketIDOff):
		return connect.CodeUnavailable
	default:
		return AuthErrorCode(err)
	}
}

func passkeyError(err error) error {
	return connect.NewError(passkeyErrorCode(err), err.Error()).WithCause(err)
}

// accessTokenOf reads the signed-in session's access token; passkeys are for
// people already signed in, never the MFA step-up cookies.
func (h *authConnectHandler) accessTokenOf(ctx context.Context) (string, error) {
	info, _ := connect.CallInfoForServerContext(ctx)
	cookie, err := h.parseCookie(info.RequestHeader(), "accessToken")
	if err != nil {
		return "", connect.NewError(connect.CodeUnauthenticated, "not signed in")
	}
	return cookie.Value, nil
}

func passkeyProto(p auth.Passkey) *authv1.Passkey {
	out := &authv1.Passkey{
		Id:        p.ID.String(),
		Name:      p.Name,
		CreatedAt: p.CreatedAt.UTC().Format(time.RFC3339),
	}
	if p.LastUsedAt != nil {
		out.LastUsedAt = p.LastUsedAt.UTC().Format(time.RFC3339)
	}
	return out
}

func parsePasskeyID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.UUID{}, connect.NewError(
			connect.CodeInvalidArgument, "invalid passkey id",
		)
	}
	return parsed, nil
}

func (h *authConnectHandler) PasskeyRegisterBegin(
	ctx context.Context,
	_ *authv1.PasskeyRegisterBeginRequest,
) (*authv1.PasskeyRegisterBeginResponse, error) {
	token, err := h.accessTokenOf(ctx)
	if err != nil {
		return nil, err
	}
	options, err := h.app.Auth.BeginPasskeyRegistration(ctx, token)
	if err != nil {
		return nil, passkeyError(err)
	}
	return &authv1.PasskeyRegisterBeginResponse{OptionsJson: string(options)}, nil
}

func (h *authConnectHandler) PasskeyRegisterFinish(
	ctx context.Context,
	req *authv1.PasskeyRegisterFinishRequest,
) (*authv1.PasskeyRegisterFinishResponse, error) {
	token, err := h.accessTokenOf(ctx)
	if err != nil {
		return nil, err
	}
	if h.app.Auth.IsRecoverySession(token) {
		return h.finishRecoveryRegistration(ctx, token, req)
	}
	info, _ := connect.CallInfoForServerContext(ctx)
	passkey, err := h.app.Auth.FinishPasskeyRegistration(
		ctx, token, req.Name, info.RequestHeader().Get("User-Agent"),
		[]byte(req.CredentialJson),
	)
	if err != nil {
		return nil, passkeyError(err)
	}
	return &authv1.PasskeyRegisterFinishResponse{Passkey: passkeyProto(*passkey)}, nil
}

func (h *authConnectHandler) ListPasskeys(
	ctx context.Context,
	_ *authv1.ListPasskeysRequest,
) (*authv1.ListPasskeysResponse, error) {
	token, err := h.accessTokenOf(ctx)
	if err != nil {
		return nil, err
	}
	passkeys, err := h.app.Auth.ListPasskeys(ctx, token)
	if err != nil {
		return nil, passkeyError(err)
	}
	hasPassword, err := h.app.Auth.HasPassword(ctx, token)
	if err != nil {
		return nil, passkeyError(err)
	}
	resp := &authv1.ListPasskeysResponse{
		Passkeys:    make([]*authv1.Passkey, 0, len(passkeys)),
		HasPassword: hasPassword,
	}
	for _, p := range passkeys {
		resp.Passkeys = append(resp.Passkeys, passkeyProto(p))
	}
	return resp, nil
}

func (h *authConnectHandler) GetPasskeyOffer(
	ctx context.Context,
	_ *authv1.GetPasskeyOfferRequest,
) (*authv1.GetPasskeyOfferResponse, error) {
	token, err := h.accessTokenOf(ctx)
	if err != nil {
		return nil, err
	}
	offer, err := h.app.Auth.ShouldOfferPasskey(ctx, token)
	if err != nil {
		return nil, passkeyError(err)
	}
	return &authv1.GetPasskeyOfferResponse{Offer: offer}, nil
}

func (h *authConnectHandler) DismissPasskeyOffer(
	ctx context.Context,
	_ *authv1.DismissPasskeyOfferRequest,
) (*authv1.DismissPasskeyOfferResponse, error) {
	token, err := h.accessTokenOf(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.app.Auth.DismissPasskeyOffer(ctx, token); err != nil {
		return nil, passkeyError(err)
	}
	return &authv1.DismissPasskeyOfferResponse{}, nil
}

func (h *authConnectHandler) RenamePasskey(
	ctx context.Context,
	req *authv1.RenamePasskeyRequest,
) (*authv1.RenamePasskeyResponse, error) {
	token, err := h.accessTokenOf(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parsePasskeyID(req.Id)
	if err != nil {
		return nil, err
	}
	if err = h.app.Auth.RenamePasskey(ctx, token, id, req.Name); err != nil {
		return nil, passkeyError(err)
	}
	return &authv1.RenamePasskeyResponse{}, nil
}

func (h *authConnectHandler) RemovePasskey(
	ctx context.Context,
	req *authv1.RemovePasskeyRequest,
) (*authv1.RemovePasskeyResponse, error) {
	token, err := h.accessTokenOf(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parsePasskeyID(req.Id)
	if err != nil {
		return nil, err
	}
	if err = h.app.Auth.RemovePasskey(ctx, token, id); err != nil {
		return nil, passkeyError(err)
	}
	return &authv1.RemovePasskeyResponse{}, nil
}

func (h *authConnectHandler) RemovePassword(
	ctx context.Context,
	_ *authv1.RemovePasswordRequest,
) (*authv1.RemovePasswordResponse, error) {
	token, err := h.accessTokenOf(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.app.Auth.RemovePassword(ctx, token); err != nil {
		return nil, passkeyError(err)
	}
	return &authv1.RemovePasswordResponse{}, nil
}

// peerIP is the caller's address as the rate limiter sees it.
func peerIP(info *connect.CallInfo) string {
	return clientIP(info.PeerAddr, info.RequestHeader().Get("X-Forwarded-For"))
}

func clientIP(peerAddr, forwardedFor string) string {
	r := &http.Request{
		RemoteAddr: peerAddr,
		Header:     http.Header{"X-Forwarded-For": []string{forwardedFor}},
	}
	ip, err := middleware.ClientIP(r)
	if err != nil {
		return peerAddr
	}
	return ip
}

func (h *authConnectHandler) PasskeySignInBegin(
	ctx context.Context,
	_ *authv1.PasskeySignInBeginRequest,
) (*authv1.PasskeySignInBeginResponse, error) {
	options, err := h.app.Auth.BeginPasskeySignIn(ctx)
	if err != nil {
		return nil, passkeyError(err)
	}
	return &authv1.PasskeySignInBeginResponse{OptionsJson: string(options)}, nil
}

func (h *authConnectHandler) PasskeySignInFinish(
	ctx context.Context,
	req *authv1.PasskeySignInFinishRequest,
) (*authv1.PasskeySignInFinishResponse, error) {
	info, _ := connect.CallInfoForServerContext(ctx)
	accessToken, refreshToken, err := h.app.Auth.FinishPasskeySignIn(
		ctx, peerIP(info), []byte(req.CredentialJson),
	)
	if err != nil {
		if errors.Is(err, auth.ErrPasskeysUnavailable) {
			return nil, passkeyError(err)
		}
		return nil, connect.NewError(SignInErrorCode(err), err.Error()).WithCause(err)
	}
	if err = h.completeMFA(
		info.ResponseHeader(), *accessToken, *refreshToken, req.RememberMe,
	); err != nil {
		return nil, err
	}
	return &authv1.PasskeySignInFinishResponse{}, nil
}

// recoverySessionExpiry is the cookie lifetime of a restricted session; its
// token expires on its own at the same time.
const recoverySessionExpiry = "10m"

func (h *authConnectHandler) RequestPasskeyRecovery(
	ctx context.Context,
	req *authv1.RequestPasskeyRecoveryRequest,
) (*authv1.RequestPasskeyRecoveryResponse, error) {
	if req.Email == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "email is required")
	}
	info, _ := connect.CallInfoForServerContext(ctx)
	if err := h.app.Auth.RequestPasskeyRecovery(
		ctx, peerIP(info), req.Email, h.app.Config.WebURL+"/auth/recover/complete",
	); err != nil {
		return nil, connect.NewError(SignInErrorCode(err), err.Error()).WithCause(err)
	}
	return &authv1.RequestPasskeyRecoveryResponse{}, nil
}

func (h *authConnectHandler) RedeemPasskeyRecovery(
	ctx context.Context,
	req *authv1.RedeemPasskeyRecoveryRequest,
) (*authv1.RedeemPasskeyRecoveryResponse, error) {
	if req.Token == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "token is required")
	}
	info, _ := connect.CallInfoForServerContext(ctx)
	accessToken, err := h.app.Auth.RedeemPasskeyRecovery(ctx, peerIP(info), req.Token)
	if err != nil {
		return nil, connect.NewError(SignInErrorCode(err), err.Error()).WithCause(err)
	}
	cookie, err := h.app.Auth.CreateCookie(
		domain.AccessScope, accessToken, recoverySessionExpiry, h.secure(),
	)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
	}
	info.ResponseHeader().Add("Set-Cookie", cookie.String())
	return &authv1.RedeemPasskeyRecoveryResponse{}, nil
}

// finishRecoveryRegistration registers the passkey of a restricted session and
// replaces its cookie with a normal session.
func (h *authConnectHandler) finishRecoveryRegistration(
	ctx context.Context,
	token string,
	req *authv1.PasskeyRegisterFinishRequest,
) (*authv1.PasskeyRegisterFinishResponse, error) {
	info, _ := connect.CallInfoForServerContext(ctx)
	auth := h.app.Auth
	passkey, accessToken, refreshToken, err := auth.FinishRecoveryPasskeyRegistration(
		ctx, peerIP(info), token, req.Name, info.RequestHeader().Get("User-Agent"),
		[]byte(req.CredentialJson),
	)
	if err != nil {
		return nil, passkeyError(err)
	}
	if err = h.completeMFA(
		info.ResponseHeader(), accessToken, refreshToken, true,
	); err != nil {
		return nil, err
	}
	return &authv1.PasskeyRegisterFinishResponse{Passkey: passkeyProto(*passkey)}, nil
}
