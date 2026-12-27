// Package jobtokens signs the token a factory job uses, instead of an account for
// every job. The token names the job and what it may do; it works while the job runs.
// It has the claims of an identity token, so an identity provider that trusts this
// api's keys could take it over.
package jobtokens

import (
	"context"
	"crypto/rsa"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"tools.xdoubleu.com/platform/api/domain"
)

const (
	// tokenType keeps these apart from the ID tokens the same key signs.
	tokenType     = "job+jwt"
	subjectPrefix = "job:"
	readScope     = ":read"
	writeScope    = ":write"
	// lifetime only bounds a token nobody ended: a job that stops ends its own.
	lifetime = 48 * time.Hour
)

// ErrJobOver refuses the token of a job that no longer runs.
var ErrJobOver = errors.New("jobtokens: the job isn't running")

var errNotJob = errors.New("jobtokens: not a job's token")

// Read is the permission to read app, Write the one to also change things in it.
func Read(app string) string { return app + readScope }

// Write is Read plus changing things.
func Write(app string) string { return app + writeScope }

type claims struct {
	jwt.RegisteredClaims

	Scope string `json:"scope"`
}

// Signer makes and checks job tokens for one address.
type Signer struct {
	key      *rsa.PrivateKey
	keyID    string
	issuer   string
	audience string
}

// NewSigner signs as issuer, for use at audience only.
func NewSigner(key *rsa.PrivateKey, keyID, issuer, audience string) *Signer {
	return &Signer{key: key, keyID: keyID, issuer: issuer, audience: audience}
}

// Issue makes the token of one job, with only these permissions.
func (s *Signer) Issue(jobID uuid.UUID, permissions ...string) (string, error) {
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: s.issuer, Subject: subjectPrefix + jobID.String(),
			Audience:  jwt.ClaimStrings{s.audience},
			ExpiresAt: jwt.NewNumericDate(now.Add(lifetime)),
			NotBefore: nil, IssuedAt: jwt.NewNumericDate(now), ID: uuid.NewString(),
		},
		Scope: strings.Join(permissions, " "),
	})
	token.Header["typ"], token.Header["kid"] = tokenType, s.keyID
	return token.SignedString(s.key)
}

func (s *Signer) read(raw string) (uuid.UUID, []string, error) {
	var c claims
	_, err := jwt.ParseWithClaims(raw, &c,
		func(t *jwt.Token) (any, error) {
			if t.Header["typ"] != tokenType {
				return nil, errNotJob
			}
			return &s.key.PublicKey, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Name}),
		jwt.WithIssuer(s.issuer), jwt.WithAudience(s.audience),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return uuid.Nil, nil, err
	}
	id, isJob := strings.CutPrefix(c.Subject, subjectPrefix)
	if !isJob {
		return uuid.Nil, nil, errNotJob
	}
	jobID, err := uuid.Parse(id)
	return jobID, strings.Fields(c.Scope), err
}

// Tokens resolves every other token.
type Tokens interface {
	ResolveToken(ctx context.Context, token string) (*domain.User, error)
}

// Resolver lets a running job in with its own token, and leaves other tokens to
// others.
type Resolver struct {
	Signer *Signer
	// Running reports whether the job runs right now.
	Running func(ctx context.Context, jobID uuid.UUID) (bool, error)
	Others  Tokens
}

// ResolveToken returns the job as an agent that holds only its permissions.
func (r Resolver) ResolveToken(ctx context.Context, raw string) (*domain.User, error) {
	if !looksLikeJob(raw) {
		return r.Others.ResolveToken(ctx, raw)
	}
	jobID, permissions, err := r.Signer.read(raw)
	if err != nil {
		return nil, err
	}
	running, err := r.Running(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if !running {
		return nil, ErrJobOver
	}
	access, write := []string{}, []string{}
	for _, permission := range permissions {
		app, level, _ := strings.Cut(permission, ":")
		if slices.Contains(access, app) {
			continue
		}
		access = append(access, app)
		if ":"+level == writeScope {
			write = append(write, app)
		}
	}
	return &domain.User{
		ID: jobID.String(), Email: "", Role: domain.RoleAgent,
		AppAccess: access, WriteAccess: write,
		PrincipalID: "", HasMFA: false, DisplayName: "", Program: false,
	}, nil
}

// looksLikeJob reads the type without checking anything; read does that.
func looksLikeJob(raw string) bool {
	var c claims
	token, _, err := jwt.NewParser().ParseUnverified(raw, &c)
	return err == nil && token.Header["typ"] == tokenType
}
