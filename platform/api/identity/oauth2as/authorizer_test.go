//nolint:exhaustruct // fakes and fixtures set only the fields a test reads
package oauth2as_test

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/identity/oauth2as"
)

type fixedClock struct{ now time.Time }

func (c *fixedClock) Now() time.Time { return c.now }

type fakeGrants struct {
	covered     bool
	coversErr   error
	rememberErr error
	remembered  []string
}

func (f *fakeGrants) Covers(context.Context, string, string, []string) (bool, error) {
	return f.covered, f.coversErr
}

func (f *fakeGrants) Remember(
	_ context.Context,
	userID, clientID string,
	_ []string,
) error {
	f.remembered = append(f.remembered, userID+"|"+clientID)
	return f.rememberErr
}

func newAuthorizer(
	grants oauth2as.ConsentGrants, clock oauth2as.Clock,
) *oauth2as.Authorizer {
	return oauth2as.NewAuthorizer(
		grants, "secret", clock, logging.NewNopLogger(),
	)
}

func TestConsentTokenIsBoundToUserRequestAndTime(t *testing.T) {
	clock := &fixedClock{now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	authz := newAuthorizer(nil, clock)
	q := url.Values{"client_id": {"c1"}, "state": {"s"}}

	token := authz.NewConsentToken("u1", q)

	assert.True(t, authz.VerifyConsent("u1", q, token))
	assert.False(t, authz.VerifyConsent("u2", q, token), "another user")
	assert.False(t, authz.VerifyConsent(
		"u1", url.Values{"client_id": {"c1"}, "state": {"other"}}, token,
	), "another request")

	clock.now = clock.now.Add(9 * time.Minute)
	assert.True(t, authz.VerifyConsent("u1", q, token))
	clock.now = clock.now.Add(2 * time.Minute)
	assert.False(t, authz.VerifyConsent("u1", q, token), "expired")
}

func TestConsentTokenNeedsTheServersSecret(t *testing.T) {
	clock := &fixedClock{now: time.Now()}
	other := oauth2as.NewAuthorizer(
		nil, "other-secret", clock, logging.NewNopLogger(),
	)
	q := url.Values{"client_id": {"c1"}}

	assert.False(t, newAuthorizer(nil, clock).
		VerifyConsent("u1", q, other.NewConsentToken("u1", q)))
}

func TestRememberedNeedsACoveringGrant(t *testing.T) {
	ctx := context.Background()
	scopes := []string{"openid"}

	covered := newAuthorizer(&fakeGrants{covered: true}, oauth2as.SystemClock{})
	assert.True(t, covered.Remembered(ctx, "u1", "c1", scopes))

	uncovered := newAuthorizer(&fakeGrants{covered: false}, oauth2as.SystemClock{})
	assert.False(t, uncovered.Remembered(ctx, "u1", "c1", scopes))

	none := newAuthorizer(nil, oauth2as.SystemClock{})
	assert.False(t, none.Remembered(ctx, "u1", "c1", scopes))
}

func TestAFailedGrantLookupMeansConsentShowsAgain(t *testing.T) {
	grants := &fakeGrants{covered: true, coversErr: errors.New("db down")}

	got := newAuthorizer(grants, oauth2as.SystemClock{}).
		Remembered(context.Background(), "u1", "c1", []string{"openid"})

	assert.False(t, got)
}

func TestRememberStoresAPersonsOwnApproval(t *testing.T) {
	ctx := context.Background()
	grants := &fakeGrants{}
	authz := newAuthorizer(grants, oauth2as.SystemClock{})

	authz.Remember(ctx, "u1", "c1", []string{"openid"})
	assert.Equal(t, []string{"u1|c1"}, grants.remembered)
}

func TestRememberIsBestEffort(t *testing.T) {
	grants := &fakeGrants{rememberErr: errors.New("db down")}

	assert.NotPanics(t, func() {
		newAuthorizer(grants, oauth2as.SystemClock{}).
			Remember(context.Background(), "u1", "c1", []string{"openid"})
		newAuthorizer(nil, oauth2as.SystemClock{}).
			Remember(context.Background(), "u1", "c1", []string{"openid"})
	})
}

var _ = require.NoError
