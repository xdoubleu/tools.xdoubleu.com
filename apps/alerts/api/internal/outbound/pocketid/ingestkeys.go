// Package pocketid gets Alerts ingest keys from Pocket ID.
package pocketid

import (
	"context"
	"strings"

	"golang.org/x/oauth2"
)

// IngestKeys is the Pocket ID client a person makes an ingest key with.
type IngestKeys struct {
	config *oauth2.Config
}

// NewIngestKeys returns the client that asks Pocket ID for an ingest key. The
// browser goes to the public address; the app asks the internal one.
func NewIngestKeys(publicURL, address, callback string) *IngestKeys {
	return &IngestKeys{config: &oauth2.Config{ //nolint:exhaustruct // no secret
		ClientID:    "alerts-ingest",
		RedirectURL: callback,
		Scopes:      []string{"openid", "groups"},
		Endpoint: oauth2.Endpoint{ //nolint:exhaustruct // only these fields are used
			AuthURL:   strings.TrimRight(publicURL, "/") + "/authorize",
			TokenURL:  strings.TrimRight(address, "/") + "/api/oidc/token",
			AuthStyle: oauth2.AuthStyleInParams,
		},
	}}
}

// AuthURL is where the browser goes to sign in and allow an ingest key.
func (k *IngestKeys) AuthURL(state, verifier string) string {
	return k.config.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

// Exchange turns the code back into the person's ingest key.
func (k *IngestKeys) Exchange(
	ctx context.Context, code, verifier string,
) (string, error) {
	token, err := k.config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return "", err
	}
	return token.AccessToken, nil
}
