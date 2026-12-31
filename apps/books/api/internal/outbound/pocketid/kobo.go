// Package pocketid gets Kobo keys from Pocket ID.
package pocketid

import (
	"context"
	"strings"

	"golang.org/x/oauth2"
)

// Kobo is the Pocket ID client a person makes a Kobo key or Kobo Gateway key with.
type Kobo struct {
	config *oauth2.Config
}

// NewKobo returns the client that asks Pocket ID for a Kobo key. The browser
// goes to the public address; the app asks the internal one.
func NewKobo(publicURL, address, callback string) *Kobo {
	return newKoboClient("kobo", publicURL, address, callback)
}

// NewKoboGateway returns the client that asks Pocket ID for a Kobo Gateway key.
func NewKoboGateway(publicURL, address, callback string) *Kobo {
	return newKoboClient("kobo-gateway", publicURL, address, callback)
}

func newKoboClient(clientID, publicURL, address, callback string) *Kobo {
	return &Kobo{config: &oauth2.Config{ //nolint:exhaustruct // no secret
		ClientID:    clientID,
		RedirectURL: callback,
		Scopes:      []string{"openid", "groups"},
		Endpoint: oauth2.Endpoint{ //nolint:exhaustruct // only these fields are used
			AuthURL:   strings.TrimRight(publicURL, "/") + "/authorize",
			TokenURL:  strings.TrimRight(address, "/") + "/api/oidc/token",
			AuthStyle: oauth2.AuthStyleInParams,
		},
	}}
}

// AuthURL is where the browser goes to sign in and allow a Kobo key.
func (k *Kobo) AuthURL(state, verifier string) string {
	return k.config.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

// Exchange turns the code back into the person's Kobo key.
func (k *Kobo) Exchange(
	ctx context.Context, code, verifier string,
) (string, error) {
	token, err := k.config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return "", err
	}
	return token.AccessToken, nil
}
