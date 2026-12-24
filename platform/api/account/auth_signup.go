package account

import (
	"context"
	"net/mail"

	"connectrpc.com/connect/v2"

	authv1 "tools.xdoubleu.com/gen/auth/v1"
	"tools.xdoubleu.com/platform/api/domain"
)

func (h *authConnectHandler) RequestSignUp(
	ctx context.Context,
	req *authv1.RequestSignUpRequest,
) (*authv1.RequestSignUpResponse, error) {
	if _, err := mail.ParseAddress(req.Email); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "a valid email is required")
	}
	info, _ := connect.CallInfoForServerContext(ctx)
	if err := h.app.Auth.RequestSignUp(
		ctx, peerIP(info), req.Email, h.app.Config.WebURL+"/auth/sign-up/complete",
	); err != nil {
		return nil, connect.NewError(SignInErrorCode(err), err.Error()).WithCause(err)
	}
	return &authv1.RequestSignUpResponse{}, nil
}

func (h *authConnectHandler) RedeemSignUp(
	ctx context.Context,
	req *authv1.RedeemSignUpRequest,
) (*authv1.RedeemSignUpResponse, error) {
	if req.Token == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "token is required")
	}
	info, _ := connect.CallInfoForServerContext(ctx)
	accessToken, email, err := h.app.Auth.RedeemSignUp(ctx, peerIP(info), req.Token)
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
	return &authv1.RedeemSignUpResponse{Email: email}, nil
}

func (h *authConnectHandler) SignUpBegin(
	ctx context.Context,
	_ *authv1.SignUpBeginRequest,
) (*authv1.SignUpBeginResponse, error) {
	token, err := h.accessTokenOf(ctx)
	if err != nil {
		return nil, err
	}
	options, err := h.app.Auth.BeginSignUp(ctx, token)
	if err != nil {
		return nil, passkeyError(err)
	}
	return &authv1.SignUpBeginResponse{OptionsJson: string(options)}, nil
}

func (h *authConnectHandler) SignUpFinish(
	ctx context.Context,
	req *authv1.SignUpFinishRequest,
) (*authv1.SignUpFinishResponse, error) {
	token, err := h.accessTokenOf(ctx)
	if err != nil {
		return nil, err
	}
	info, _ := connect.CallInfoForServerContext(ctx)
	passkey, accessToken, refreshToken, err := h.app.Auth.FinishSignUp(
		ctx, token, req.Name, info.RequestHeader().Get("User-Agent"),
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
	return &authv1.SignUpFinishResponse{Passkey: passkeyProto(*passkey)}, nil
}
