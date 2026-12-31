package alerts

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
)

// timeout is for one outbound delivery. The server itself answers within 10
// seconds.
const timeout = 10 * time.Second

// Settings are what Alerts gets from outside.
type Settings struct {
	// Client sends every request to Todos hooks.
	Client *http.Client
	// BoardHookURL is where alert deliveries for the Factory board go.
	BoardHookURL string
	// connectionsAddress/key let the app ask Connections for platform tokens.
	connectionsAddress, connectionsKey string
	// githubRepo, sentryOrg and sentryProjects are the admin-picked monitoring
	// scope. They are Alerts' own config; credentials still come from Connections.
	githubRepo, sentryOrg string
	sentryProjects        []string
	metricsToken          string
}

// ReadSettings refuses to go on with a malformed board hook.
func ReadSettings(env func(string) string) (Settings, error) {
	boardHookURL := env("TODOS_BOARD_HOOK_URL")
	if boardHookURL != "" {
		var err error
		_, boardHookURL, err = domain.NormalizeTodoHook("Factory board", boardHookURL)
		if err != nil {
			return Settings{}, fmt.Errorf("TODOS_BOARD_HOOK_URL: %w", err)
		}
	}
	return Settings{
		Client: &http.Client{
			Timeout: timeout,
			// Our hooks go to the address we chose, not to where that one points.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		BoardHookURL:       boardHookURL,
		connectionsAddress: strings.TrimSpace(env("CONNECTIONS_ADDRESS")),
		connectionsKey:     strings.TrimSpace(env("CONNECTIONS_KEY")),
		githubRepo:         strings.TrimSpace(env("ALERTS_GITHUB_REPO")),
		sentryOrg:          strings.TrimSpace(env("ALERTS_SENTRY_ORG")),
		sentryProjects:     splitList(env("ALERTS_SENTRY_PROJECTS")),
		metricsToken:       env("OBSERVABILITY_INGEST_SECRET"),
	}, nil
}

func splitList(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n'
	})
}
