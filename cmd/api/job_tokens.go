package main

import (
	"context"
	"crypto/rsa"

	"github.com/google/uuid"

	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/identity/jobtokens"
	"tools.xdoubleu.com/platform/api/identity/oauth2as"
)

// jobTokens lets factory jobs use the MCP server with a token of their own.
type jobTokens struct {
	signer *jobtokens.Signer
	// running is the factory's answer; it is set once the factory is built.
	running func(ctx context.Context, jobID uuid.UUID) (bool, error)
}

func newJobTokens(key *rsa.PrivateKey, cfg config.Config) *jobTokens {
	return &jobTokens{
		signer: jobtokens.NewSigner(
			key, oauth2as.OIDCKeyID(key), cfg.AuthIssuer, cfg.APIURL+appsMCPPath,
		),
		running: nil,
	}
}

// or resolves a job's token, and leaves every other to others.
func (t *jobTokens) or(others jobtokens.Tokens) jobtokens.Resolver {
	return jobtokens.Resolver{Signer: t.signer, Running: t.running, Others: others}
}
