package jobtokens

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/domain"
)

const (
	issuer   = "https://api.example.com"
	audience = "https://api.example.com/apps/mcp"
)

var errOthers = errors.New("left to others")

type others struct{}

func (others) ResolveToken(context.Context, string) (*domain.User, error) {
	return nil, errOthers
}

func newKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	return key
}

func resolver(signer *Signer, running ...uuid.UUID) Resolver {
	return Resolver{
		Signer: signer, Others: others{},
		Running: func(_ context.Context, id uuid.UUID) (bool, error) {
			for _, r := range running {
				if r == id {
					return true, nil
				}
			}
			return false, nil
		},
	}
}

func TestARunningJobHoldsOnlyItsPermissions(t *testing.T) {
	signer, job := NewSigner(newKey(t), "k", issuer, audience), uuid.New()
	raw, err := signer.Issue(job, Write("factory"), Read("observability"))
	require.NoError(t, err)

	user, err := resolver(signer, job).ResolveToken(t.Context(), raw)
	require.NoError(t, err)
	assert.Equal(t, job.String(), user.ID)
	assert.Equal(t, domain.RoleAgent, user.Role)
	assert.Equal(t, []string{"factory", "observability"}, user.AppAccess)
	assert.Equal(t, []string{"factory"}, user.WriteAccess)
	assert.False(t, user.CanManage("factory"))
}

func TestAJobsTokenEndsWithTheJob(t *testing.T) {
	signer, job := NewSigner(newKey(t), "k", issuer, audience), uuid.New()
	raw, err := signer.Issue(job, Write("factory"))
	require.NoError(t, err)
	_, err = resolver(signer, uuid.New()).ResolveToken(t.Context(), raw)
	require.ErrorIs(t, err, ErrJobOver)

	unknown := resolver(signer)
	unknown.Running = func(context.Context, uuid.UUID) (bool, error) {
		return true, errOthers
	}
	_, err = unknown.ResolveToken(t.Context(), raw)
	require.ErrorIs(t, err, errOthers, "not knowing isn't running")
}

func TestOtherTokensAreLeftToOthers(t *testing.T) {
	signer := NewSigner(newKey(t), "k", issuer, audience)
	session, err := jwt.NewWithClaims(
		jwt.SigningMethodHS256, jwt.MapClaims{"sub": "someone"},
	).SignedString([]byte("secret"))
	require.NoError(t, err)
	for _, raw := range []string{"", "opaque", session} {
		_, err = resolver(signer).ResolveToken(t.Context(), raw)
		require.ErrorIs(t, err, errOthers)
	}
}

func TestAForgedOrMisplacedJobTokenIsRefused(t *testing.T) {
	key, job := newKey(t), uuid.New()
	signer := NewSigner(key, "k", issuer, audience)
	good := jwt.MapClaims{
		"iss": issuer, "aud": audience, "sub": "job:" + job.String(),
		"exp": time.Now().Add(time.Hour).Unix(), "scope": "factory:write",
	}
	sign := func(change jwt.MapClaims, method jwt.SigningMethod, with any) string {
		all := jwt.MapClaims{}
		for _, claims := range []jwt.MapClaims{good, change} {
			for name, value := range claims {
				all[name] = value
			}
		}
		token := jwt.NewWithClaims(method, all)
		token.Header["typ"] = tokenType
		raw, err := token.SignedString(with)
		require.NoError(t, err)
		return raw
	}
	rs, past := jwt.SigningMethodRS256, time.Now().Add(-time.Hour).Unix()
	_, err := resolver(signer, job).ResolveToken(t.Context(), sign(nil, rs, key))
	require.NoError(t, err, "the token the others differ from")

	for name, raw := range map[string]string{
		"another key":     sign(nil, rs, newKey(t)),
		"no signature":    sign(nil, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType),
		"a shared secret": sign(nil, jwt.SigningMethodHS256, []byte("k")),
		"another issuer":  sign(jwt.MapClaims{"iss": "https://x"}, rs, key),
		"another address": sign(jwt.MapClaims{"aud": "https://x"}, rs, key),
		"ended":           sign(jwt.MapClaims{"exp": past}, rs, key),
		"no end":          sign(jwt.MapClaims{"exp": nil}, rs, key),
		"a person":        sign(jwt.MapClaims{"sub": job.String()}, rs, key),
		"no job":          sign(jwt.MapClaims{"sub": "job:x"}, rs, key),
	} {
		_, err = resolver(signer, job).ResolveToken(t.Context(), raw)
		require.Error(t, err, name)
		require.NotErrorIs(t, err, errOthers, name)
	}
}
