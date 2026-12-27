// Package adapters holds what pocketid needs from outside: Pocket ID itself and
// the table of links.
package adapters

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"tools.xdoubleu.com/platform/api/identity/pocketid"
)

var (
	_ pocketid.IdentityProvider = (*Provider)(nil)
	_ pocketid.Directory        = (*Provider)(nil)
)

const (
	requestTimeout = 10 * time.Second
	// renewBefore is how long before its end an access token is replaced.
	renewBefore = time.Minute
)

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
	options := []oauth2.AuthCodeOption{
		oidc.Nonce(a.Nonce), oauth2.S256ChallengeOption(a.Verifier),
	}
	if a.Confirm {
		options = append(options, oauth2.SetAuthURLParam("prompt", "login"))
	}
	return p.config(provider).AuthCodeURL(a.State, options...), nil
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
		AuthTime int64    `json:"auth_time"`
	}
	if err = idToken.Claims(&claims); err != nil {
		return none, err
	}
	if idToken.Subject == "" {
		return none, errors.New("pocketid: no subject")
	}
	return pocketid.Identity{
		Subject: idToken.Subject, Username: claims.Username, Groups: claims.Groups,
		// Without the claim this is 1970, which is never recent.
		SignedInAt: time.Unix(claims.AuthTime, 0),
		Grant:      grantFrom(token),
	}, nil
}

// WhoIs asks Pocket ID who g belongs to now. Pocket ID refuses when the account
// is disabled or deleted, or may no longer use this app.
func (p *Provider) WhoIs(
	ctx context.Context, g pocketid.Grant, renewed func(pocketid.Grant) error,
) (pocketid.Identity, error) {
	var none pocketid.Identity
	provider, err := p.discover(ctx)
	if err != nil {
		return none, err
	}
	fresh := time.Until(g.Expiry) > renewBefore
	if fresh {
		who, askErr := p.userInfo(ctx, provider, g)
		if !errors.Is(askErr, pocketid.ErrRefused) {
			return who, askErr
		}
		// The token may only have been withdrawn early; renewing settles it.
	}
	if g, err = p.renew(ctx, provider, g); err != nil {
		return none, err
	}
	if err = renewed(g); err != nil {
		return none, err
	}
	return p.userInfo(ctx, provider, g)
}

func (p *Provider) renew(
	ctx context.Context, provider *oidc.Provider, g pocketid.Grant,
) (pocketid.Grant, error) {
	//nolint:exhaustruct //only the refresh token is used
	old := &oauth2.Token{RefreshToken: g.RefreshToken}
	token, err := p.config(provider).
		TokenSource(oidc.ClientContext(ctx, p.client), old).Token()
	var refused *oauth2.RetrieveError
	if errors.As(err, &refused) &&
		(refused.ErrorCode == "invalid_grant" || refused.ErrorCode == "access_denied") {
		return g, fmt.Errorf("%w: %s", pocketid.ErrRefused, refused.ErrorCode)
	}
	if err != nil {
		return g, err
	}
	return grantFrom(token), nil
}

func (p *Provider) userInfo(
	ctx context.Context, provider *oidc.Provider, g pocketid.Grant,
) (pocketid.Identity, error) {
	var none pocketid.Identity
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, provider.UserInfoEndpoint(), nil,
	)
	if err != nil {
		return none, err
	}
	req.Header.Set("Authorization", "Bearer "+g.AccessToken)
	res, err := p.client.Do(req)
	if err != nil {
		return none, err
	}
	defer func() { _ = res.Body.Close() }()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return none, pocketid.ErrRefused
	default:
		return none, fmt.Errorf("pocketid: userinfo answered %s", res.Status)
	}
	var claims struct {
		Subject  string   `json:"sub"`
		Username string   `json:"preferred_username"`
		Groups   []string `json:"groups"`
	}
	if err = json.NewDecoder(res.Body).Decode(&claims); err != nil {
		return none, err
	}
	return pocketid.Identity{
		Subject: claims.Subject, Username: claims.Username, Groups: claims.Groups,
		SignedInAt: time.Time{}, Grant: g,
	}, nil
}

func grantFrom(token *oauth2.Token) pocketid.Grant {
	return pocketid.Grant{
		AccessToken: token.AccessToken, RefreshToken: token.RefreshToken,
		Expiry: token.Expiry,
	}
}

func (p *Provider) config(provider *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{ //nolint:exhaustruct //a public client has no secret
		ClientID:    p.clientID,
		Endpoint:    provider.Endpoint(),
		RedirectURL: p.redirectURL,
		// offline_access: asking about someone goes on after they sign out of
		// Pocket ID, because their session here does too.
		Scopes: []string{
			oidc.ScopeOpenID, "profile", "groups", oidc.ScopeOfflineAccess,
		},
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
