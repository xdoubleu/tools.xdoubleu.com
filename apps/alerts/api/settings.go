package alerts

import (
	"fmt"
	"net/http"
	"time"

	"tools.xdoubleu.com/kit/api/crypto"
)

// timeout is for one outbound delivery. The server itself answers within 10
// seconds.
const timeout = 10 * time.Second

// Settings are what Alerts gets from outside.
type Settings struct {
	sealer             *crypto.Sealer
	alertmanagerSecret string
	sentrySecret       string
	posthogSecret      string
	// Client sends every request to Todos hooks and Slack.
	Client *http.Client
}

// ReadSettings refuses to go on without a key to seal the stored secrets with.
// A sender without a secret just can't deliver alerts.
func ReadSettings(env func(string) string) (Settings, error) {
	sealer, err := crypto.New(env("ENCRYPTION_KEY"))
	if err != nil {
		return Settings{}, fmt.Errorf("ENCRYPTION_KEY: %w", err)
	}
	return Settings{
		sealer:             sealer,
		alertmanagerSecret: env("ALERTMANAGER_WEBHOOK_SECRET"),
		sentrySecret:       env("ALERTS_SENTRY_WEBHOOK_SECRET"),
		posthogSecret:      env("POSTHOG_WEBHOOK_SECRET"),
		Client: &http.Client{
			Timeout: timeout,
			// Our hooks go to the address we chose, not to where that one points.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}
