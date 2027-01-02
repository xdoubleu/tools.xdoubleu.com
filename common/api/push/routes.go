package push

import (
	"context"
	"errors"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"

	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/contexttools"
	"tools.xdoubleu.com/common/api/rest"
)

// Routes adds the push endpoints for signed-in users of the app.
func (s *Service) Routes(r *gate.Router) {
	api := rest.New("Push").On(r.Users())
	huma.Get(api, "/push/config", s.getConfig)
	huma.Post(api, "/push/subscriptions", s.subscribe)
	huma.Post(api, "/push/unsubscribe", s.unsubscribe)
	huma.Post(api, "/push/test", s.test)
}

type ConfigView struct {
	Enabled   bool   `json:"enabled"`
	PublicKey string `json:"publicKey"`
}

type configResponse struct{ Body ConfigView }

func (s *Service) getConfig(
	_ context.Context, _ *struct{},
) (*configResponse, error) {
	enabled := s.sender != nil && s.publicKey != ""
	return &configResponse{Body: ConfigView{
		Enabled:   enabled,
		PublicKey: s.publicKey,
	}}, nil
}

type subscriptionRequest struct{ Body Input }

func (s *Service) subscribe(
	ctx context.Context, in *subscriptionRequest,
) (*struct{}, error) {
	err := s.Subscribe(ctx, userID(ctx), in.Body)
	if err != nil {
		return nil, s.answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}

type unsubscribeRequest struct {
	Body struct {
		Endpoint string `json:"endpoint" maxLength:"2048"`
	}
}

func (s *Service) unsubscribe(
	ctx context.Context, in *unsubscribeRequest,
) (*struct{}, error) {
	if err := s.Unsubscribe(ctx, userID(ctx), in.Body.Endpoint); err != nil {
		return nil, s.answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}

func testNotification() Notification {
	return Notification{
		Title: "Notifications are on",
		Body:  "This phone will get notifications.",
		URL:   "/",
		Tag:   "push-test",
	}
}

type testResponse struct {
	Body struct {
		Sent int `json:"sent"`
	}
}

func (s *Service) test(ctx context.Context, _ *struct{}) (*testResponse, error) {
	sent, err := s.Notify(ctx, userID(ctx), testNotification())
	if err != nil {
		return nil, s.answer(ctx, err)
	}
	var out testResponse
	out.Body.Sent = sent
	return &out, nil
}

func userID(ctx context.Context) string {
	return contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey).ID
}

func (s *Service) answer(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, ErrNotConfigured):
		return huma.Error503ServiceUnavailable(err.Error())
	case errors.Is(err, ErrInvalidSubscription):
		return huma.Error422UnprocessableEntity(err.Error())
	default:
		if s.logger != nil {
			s.logger.ErrorContext(ctx, "push request failed", slog.Any("error", err))
		}
		return huma.Error500InternalServerError("internal error")
	}
}
