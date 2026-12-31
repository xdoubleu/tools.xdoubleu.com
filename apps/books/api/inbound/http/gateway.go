package http

import "context"

// KoboGatewayKey is where the visitor goes to Pocket ID to make a key for the
// Kobo Gateway's updates.
type KoboGatewayKey struct {
	URL string `json:"url"`
}

// KoboGatewayKeyFinish is Pocket ID's answer for a Kobo Gateway key.
type KoboGatewayKeyFinish struct {
	Body struct {
		State string `json:"state"`
		Code  string `json:"code"`
	}
}

// KoboGatewayToken is the key Pocket ID gave for the Kobo Gateway. It is shown
// once, to the browser that hands it to the helper's Keychain.
type KoboGatewayToken struct {
	Token string `json:"token"`
}

func (h *Handler) startKoboGatewayKey(
	ctx context.Context, _ *struct{},
) (*answer[KoboGatewayKey], error) {
	url, err := h.services.GatewayKeys.Start(visitor(ctx))
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[KoboGatewayKey]{Body: KoboGatewayKey{URL: url}}, nil
}

func (h *Handler) finishKoboGatewayKey(
	ctx context.Context, in *KoboGatewayKeyFinish,
) (*answer[KoboGatewayToken], error) {
	token, err := h.services.GatewayKeys.Finish(
		ctx, in.Body.State, in.Body.Code, visitor(ctx),
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[KoboGatewayToken]{Body: KoboGatewayToken{Token: token}}, nil
}
