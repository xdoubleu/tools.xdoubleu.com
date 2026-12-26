// Package adapters holds what pocketid needs from outside: Pocket ID itself and
// the table of links.
package adapters

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"tools.xdoubleu.com/platform/api/identity/pocketid"
)

var _ pocketid.IdentityProvider = (*Provider)(nil)

const requestTimeout = 10 * time.Second

// Provider talks to Pocket ID as a public client with PKCE, so it has no secret.
type Provider struct {
	issuer      string
	clientID    string
	redirectURL string
	client      *http.Client

	mu         sync.Mutex
	discovered *oidc.Provider
}

// NewProvider makes no request: the api also starts while Pocket ID is down.
func NewProvider(issuer, clientID, redirectURL string) *Provider {
	return &Provider{
		issuer:      issuer,
		clientID:    clientID,
		redirectURL: redirectURL,
		client: &http.Client{
			Timeout: requestTimeout,
		},
		mu:         sync.Mutex{},
		discovered: nil,
	}
}

// AuthURL is where the browser goes to sign in for a.
func (p *Provider) AuthURL(ctx context.Context, a pocketid.Attempt) (string, error) {
	provider, err := p.discover(ctx)
	if err != nil {
		return "", err
	}
	return p.config(provider).AuthCodeURL(
		a.State, oidc.Nonce(a.Nonce), oauth2.S256ChallengeOption(a.Verifier),
	), nil
}

// Identify trades code for an ID token and checks its signature, issuer,
// audience, expiry and nonce.
func (p *Provider) Identify(
	ctx context.Context,
	a pocketid.Attempt,
	code string,
) (pocketid.Identity, error) {
	var none pocketid.Identity
	provider, err := p.discover(ctx)
	if err != nil {
		return none, err
	}
	token, err := p.config(provider).Exchange(
		oidc.ClientContext(ctx, p.client), code, oauth2.VerifierOption(a.Verifier),
	)
	if err != nil {
		return none, err
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return none, errors.New("pocketid: no ID token")
	}
	//nolint:exhaustruct //every check stays on
	idToken, err := provider.Verifier(&oidc.Config{ClientID: p.clientID}).
		Verify(ctx, raw)
	if err != nil {
		return none, err
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(a.Nonce)) != 1 {
		return none, errors.New("pocketid: nonce mismatch")
	}
	var claims struct {
		Username string   `json:"preferred_username"`
		Groups   []string `json:"groups"`
	}
	if err = idToken.Claims(&claims); err != nil {
		return none, err
	}
	if idToken.Subject == "" {
		return none, errors.New("pocketid: no subject")
	}
	return pocketid.Identity{
		Subject: idToken.Subject, Username: claims.Username, Groups: claims.Groups,
	}, nil
}

func (p *Provider) config(provider *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{ //nolint:exhaustruct //a public client has no secret
		ClientID:    p.clientID,
		Endpoint:    provider.Endpoint(),
		RedirectURL: p.redirectURL,
		Scopes:      []string{oidc.ScopeOpenID, "profile", "groups"},
	}
}

// discover reads Pocket ID's configuration once and tries again after a failure.
func (p *Provider) discover(ctx context.Context) (*oidc.Provider, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.discovered != nil {
		return p.discovered, nil
	}
	// Later key refreshes reuse this context, so it must outlive the request.
	provider, err := oidc.NewProvider(
		oidc.ClientContext(context.WithoutCancel(ctx), p.client), p.issuer,
	)
	if err != nil {
		return nil, err
	}
	p.discovered = provider
	return provider, nil
}
