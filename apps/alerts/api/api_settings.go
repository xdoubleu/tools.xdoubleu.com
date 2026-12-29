package alerts

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	"tools.xdoubleu.com/platform/api/rest"
)

// SettingsView says whether Slack is configured, never the webhook itself.
type SettingsView struct {
	SlackConfigured bool `json:"slackConfigured"`
}

type settingsAnswer struct{ Body SettingsView }

type slackWebhookInput struct {
	Body struct {
		// Empty clears the webhook.
		SlackWebhookURL string `json:"slackWebhookUrl"`
	}
}

func (a *Alerts) settingsRoutes(api huma.API) {
	huma.Get(api, "/alerts/settings", a.getSettings)
	huma.Put(api, "/alerts/settings", a.putSettings)
}

func (a *Alerts) settingsErrors() rest.Errors {
	return rest.NewErrors(a.Logger,
		rest.Status{Err: domain.ErrInvalid, Status: http.StatusUnprocessableEntity},
	)
}

func (a *Alerts) getSettings(
	ctx context.Context, _ *struct{},
) (*settingsAnswer, error) {
	set, err := a.store.SlackSettings(ctx)
	if err != nil {
		return nil, a.settingsErrors().Answer(ctx, err)
	}
	return &settingsAnswer{Body: SettingsView{
		SlackConfigured: set.SlackConfigured,
	}}, nil
}

func (a *Alerts) putSettings(
	ctx context.Context, in *slackWebhookInput,
) (*settingsAnswer, error) {
	rawURL, err := domain.NormalizeSlackWebhook(in.Body.SlackWebhookURL)
	if err != nil {
		return nil, a.settingsErrors().Answer(ctx, err)
	}
	sealed, err := a.store.Seal(rawURL)
	if err != nil {
		return nil, a.settingsErrors().Answer(ctx, err)
	}
	if err = a.store.SetSlackWebhook(ctx, sealed); err != nil {
		return nil, a.settingsErrors().Answer(ctx, err)
	}
	return &settingsAnswer{Body: SettingsView{SlackConfigured: rawURL != ""}}, nil
}
