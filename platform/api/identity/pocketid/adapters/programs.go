package adapters

import (
	"context"
	"errors"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"

	"tools.xdoubleu.com/platform/api/identity/pocketid"
)

// ProgramTokens reads the tokens programs get from Pocket ID for one address.
type ProgramTokens struct {
	provider *Provider
	resource string
}

var _ pocketid.ProgramDirectory = (*ProgramTokens)(nil)

// NewProgramTokens accepts only tokens issued for resource, so a token for another
// service can't be used here.
func NewProgramTokens(provider *Provider, resource string) *ProgramTokens {
	return &ProgramTokens{provider: provider, resource: resource}
}

// ReadToken checks raw's signature, issuer, address and end date.
func (t *ProgramTokens) ReadToken(
	ctx context.Context, raw string,
) (pocketid.ProgramToken, error) {
	var none pocketid.ProgramToken
	provider, err := t.provider.discover(ctx)
	if err != nil {
		return none, err
	}
	//nolint:exhaustruct //every check stays on; the client ID is the audience
	token, err := provider.Verifier(&oidc.Config{ClientID: t.resource}).Verify(ctx, raw)
	if err != nil {
		return none, err
	}
	if token.Subject == "" {
		return none, errors.New("pocketid: no subject")
	}
	var claims struct {
		Scope string `json:"scope"`
	}
	if err = token.Claims(&claims); err != nil {
		return none, err
	}
	return pocketid.ProgramToken{
		Subject: token.Subject, Scopes: strings.Fields(claims.Scope),
		Expiry: token.Expiry,
	}, nil
}

// WhoGave asks Pocket ID with the program's own token.
func (t *ProgramTokens) WhoGave(
	ctx context.Context, raw string,
) (pocketid.Identity, error) {
	var none pocketid.Identity
	provider, err := t.provider.discover(ctx)
	if err != nil {
		return none, err
	}
	//nolint:exhaustruct //a program's token is never renewed here
	return t.provider.userInfo(ctx, provider, pocketid.Grant{AccessToken: raw})
}
