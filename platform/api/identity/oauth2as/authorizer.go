package oauth2as

import (
	"context"
	"log/slog"
	"net/url"
	"time"
)

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// SystemClock is the wall clock.
type SystemClock struct{}

// Now is the current time.
func (SystemClock) Now() time.Time { return time.Now() }

// Authorizer holds the consent rules: who a client is authorized as, which
// approvals are remembered, and the consent token an approval needs.
type Authorizer struct {
	grants ConsentGrants
	secret []byte
	clock  Clock
	logger *slog.Logger
}

// NewAuthorizer builds an Authorizer. grants may be nil: then no approval is
// remembered. secret signs consent tokens.
func NewAuthorizer(
	grants ConsentGrants,
	secret string,
	clock Clock,
	logger *slog.Logger,
) *Authorizer {
	return &Authorizer{
		grants: grants, secret: []byte(secret), clock: clock, logger: logger,
	}
}

// NewConsentToken is what the consent page presents to approve the request q.
func (a *Authorizer) NewConsentToken(userID string, q url.Values) string {
	return newConsentToken(a.secret, userID, q, a.clock.Now())
}

// VerifyConsent reports whether token is a live consent token for this user and
// request.
func (a *Authorizer) VerifyConsent(userID string, q url.Values, token string) bool {
	return verifyConsentToken(a.secret, userID, q, token, a.clock.Now())
}

// Remembered reports whether the user already approved this client for every
// scope, so the consent page can be skipped. A delegation is never remembered,
// and any failure means "no".
func (a *Authorizer) Remembered(
	ctx context.Context, userID, clientID string, scopes []string,
) bool {
	if a.grants == nil {
		return false
	}
	covered, err := a.grants.Covers(ctx, userID, clientID, scopes)
	if err != nil {
		a.logger.WarnContext(ctx, "oauth2 consent grant lookup failed", "error", err)
		return false
	}
	return covered
}

// Remember stores a person's own approval. It is best effort: a failure only
// means consent shows again next time.
func (a *Authorizer) Remember(
	ctx context.Context, userID, clientID string, scopes []string,
) {
	if a.grants == nil {
		return
	}
	if err := a.grants.Remember(ctx, userID, clientID, scopes); err != nil {
		a.logger.WarnContext(ctx, "oauth2 consent grant not stored", "error", err)
	}
}
