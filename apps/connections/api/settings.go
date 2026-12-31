package connections

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/kit/api/crypto"
)

// timeout is for one question to another service. The server itself answers
// within 10 seconds.
const timeout = 5 * time.Second

// Settings are what Connections gets from outside.
type Settings struct {
	// address is where people come back to after signing in elsewhere.
	address                                string
	sealer                                 *crypto.Sealer
	registered                             map[domain.Site]domain.Registration
	pocketIDAddress, pocketIDResource      string
	pocketIDClientID, pocketIDClientSecret string
	// slackToken is of our own Slack app; without it nothing goes to Slack.
	slackToken string
	// slackSecret shows that a request comes from Slack; without it none counts.
	slackSecret string
	// Without mailKey or mailFrom there is no mail.
	mailKey, mailFrom string
	// Client sends every request to other services.
	Client *http.Client
}

// ReadSettings refuses to go on without a key to seal the tokens with. A service
// that is missing just can't be connected, and without Pocket ID no app gets a
// person's token.
func ReadSettings(env func(string) string) (Settings, error) {
	sealer, err := crypto.New(env("ENCRYPTION_KEY"))
	if err != nil {
		return Settings{}, fmt.Errorf("ENCRYPTION_KEY: %w", err)
	}
	// Pocket ID's own API is identified by its public address, not the
	// container address the requests go to.
	pocketIDResource := strings.TrimRight(env("POCKET_ID_URL"), "/")
	if pocketIDResource != "" {
		pocketIDResource += "/api"
	}
	pocketIDClientID := env("POCKET_ID_CLIENT_ID")
	if pocketIDClientID == "" {
		pocketIDClientID = "connections-api"
	}
	return Settings{
		address: "https://connections.xdoubleu.com",
		sealer:  sealer,
		registered: map[domain.Site]domain.Registration{
			domain.GitHub: {
				ID: env("GITHUB_CLIENT_ID"), Secret: env("GITHUB_CLIENT_SECRET"),
			},
			domain.Sentry: {
				ID: env("SENTRY_CLIENT_ID"), Secret: env("SENTRY_CLIENT_SECRET"),
			},
			domain.Todoist: {
				ID: env("TODOIST_CLIENT_ID"), Secret: env("TODOIST_CLIENT_SECRET"),
			},
		},
		pocketIDAddress:      env("POCKET_ID_ADDRESS"),
		pocketIDResource:     pocketIDResource,
		pocketIDClientID:     pocketIDClientID,
		pocketIDClientSecret: env("POCKET_ID_CLIENT_SECRET"),
		slackToken:           env("SLACK_BOT_TOKEN"),
		slackSecret:          env("SLACK_SIGNING_SECRET"),
		mailKey:              env("RESEND_API_KEY"),
		mailFrom:             env("EMAIL_FROM"),
		Client: &http.Client{
			Timeout: timeout,
			// Our keys go to the address we chose, not to where that one points.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}
