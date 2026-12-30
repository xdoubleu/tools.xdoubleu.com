// Package pocketid gets Todo hook keys from Pocket ID.
package pocketid

import (
	"context"
	"strings"

	"golang.org/x/oauth2"
)

// TodoHooks is the Pocket ID client a person makes a Todo hook key with.
type TodoHooks struct {
	config *oauth2.Config
}

// NewTodoHooks returns the client that asks Pocket ID for a hook key. The
// browser goes to the public address; the app asks the internal one.
func NewTodoHooks(publicURL, address, callback string) *TodoHooks {
	return &TodoHooks{config: &oauth2.Config{ //nolint:exhaustruct // no secret
		ClientID:    "todos-hooks",
		RedirectURL: callback,
		Scopes:      []string{"openid", "groups"},
		Endpoint: oauth2.Endpoint{ //nolint:exhaustruct // only these fields are used
			AuthURL:   strings.TrimRight(publicURL, "/") + "/authorize",
			TokenURL:  strings.TrimRight(address, "/") + "/api/oidc/token",
			AuthStyle: oauth2.AuthStyleInParams,
		},
	}}
}

// AuthURL is where the browser goes to sign in and allow a hook key.
func (t *TodoHooks) AuthURL(state, verifier string) string {
	return t.config.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

// Exchange turns the code back into the person's hook key.
func (t *TodoHooks) Exchange(
	ctx context.Context, code, verifier string,
) (string, error) {
	token, err := t.config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return "", err
	}
	return token.AccessToken, nil
}
