package alerts

import (
	"fmt"
	"net/http"
	"time"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	"tools.xdoubleu.com/kit/api/crypto"
)

// timeout is for one outbound delivery. The server itself answers within 10
// seconds.
const timeout = 10 * time.Second

// Settings are what Alerts gets from outside.
type Settings struct {
	sealer *crypto.Sealer
	// Client sends every request to Todos hooks and Slack.
	Client *http.Client
	// BoardHookURL is where alert deliveries for the Factory board go.
	BoardHookURL string
}

// ReadSettings refuses to go on without a key to seal the stored secrets with.
func ReadSettings(env func(string) string) (Settings, error) {
	sealer, err := crypto.New(env("ENCRYPTION_KEY"))
	if err != nil {
		return Settings{}, fmt.Errorf("ENCRYPTION_KEY: %w", err)
	}
	boardHookURL := env("TODOS_BOARD_HOOK_URL")
	if boardHookURL != "" {
		_, boardHookURL, err = domain.NormalizeTodoHook("Factory board", boardHookURL)
		if err != nil {
			return Settings{}, fmt.Errorf("TODOS_BOARD_HOOK_URL: %w", err)
		}
	}
	return Settings{
		sealer: sealer,
		Client: &http.Client{
			Timeout: timeout,
			// Our hooks go to the address we chose, not to where that one points.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		BoardHookURL: boardHookURL,
	}, nil
}
