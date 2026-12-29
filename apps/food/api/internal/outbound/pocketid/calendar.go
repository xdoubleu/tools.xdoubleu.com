// Package pocketid gets calendar keys from Pocket ID.
package pocketid

import (
	"context"
	"strings"

	"golang.org/x/oauth2"
)

// Calendar is the Pocket ID client a person makes a calendar key with.
type Calendar struct {
	config *oauth2.Config
}

// NewCalendar returns the client that asks Pocket ID for a calendar key. The
// browser goes to the public address; the app asks the internal one.
func NewCalendar(publicURL, address, callback string) *Calendar {
	return &Calendar{config: &oauth2.Config{ //nolint:exhaustruct // no secret
		ClientID:    "calendar",
		RedirectURL: callback,
		Scopes:      []string{"openid", "groups"},
		Endpoint: oauth2.Endpoint{ //nolint:exhaustruct // only these fields are used
			AuthURL:   strings.TrimRight(publicURL, "/") + "/authorize",
			TokenURL:  strings.TrimRight(address, "/") + "/api/oidc/token",
			AuthStyle: oauth2.AuthStyleInParams,
		},
	}}
}

// AuthURL is where the browser goes to sign in and allow a calendar key.
func (c *Calendar) AuthURL(state, verifier string) string {
	return c.config.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

// Exchange turns the code back into the person's calendar key.
func (c *Calendar) Exchange(
	ctx context.Context, code, verifier string,
) (string, error) {
	token, err := c.config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return "", err
	}
	return token.AccessToken, nil
}
