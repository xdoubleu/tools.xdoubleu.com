package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// factorLookupStore fails or finds the verified-factor lookup; every other
// store method is unused here.
type factorLookupStore struct {
	accountStore
	totpStore
	err error
	// passwordless makes GetUserByID return a user with no password hash;
	// userErr fails that lookup.
	passwordless bool
	userErr      error
}

func lookupStore(err error, passwordless bool, userErr error) factorLookupStore {
	//nolint:exhaustruct // the embedded stores are unused
	return factorLookupStore{err: err, passwordless: passwordless, userErr: userErr}
}

func (s factorLookupStore) GetUserByID(context.Context, string) (*User, error) {
	if s.userErr != nil {
		return nil, s.userErr
	}
	user := &User{} //nolint:exhaustruct // only the hash matters
	if !s.passwordless {
		user.PasswordHash = new("hash")
	}
	return user, nil
}

func (s factorLookupStore) GetVerifiedTOTPFactor(
	context.Context, string,
) (*TOTPFactor, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &TOTPFactor{}, nil //nolint:exhaustruct // presence is all that matters
}

func TestRequireMFAIfEnrolled(t *testing.T) {
	dbErr := errors.New("db down")
	cases := []struct {
		name  string
		store factorLookupStore
		aal   string
		want  error
	}{
		{"aal2 skips the lookup", lookupStore(dbErr, false, nil), aal2, nil},
		{"no factor", lookupStore(errNotFound, false, nil), aal1, nil},
		{"enrolled", lookupStore(nil, false, nil), aal1, errMFARequired},
		{"lookup failure fails closed", lookupStore(dbErr, false, nil), aal1, dbErr},
		{"passwordless skips TOTP", lookupStore(nil, true, nil), aal1, nil},
		{"user lookup failure fails closed", lookupStore(nil, false, dbErr), aal1, dbErr},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			//nolint:exhaustruct // only the account and factor stores are read
			service := &LocalService{accounts: tc.store, totp: tc.store}
			err := service.requireMFAIfEnrolled(t.Context(), "user", tc.aal)
			if tc.want == nil {
				require.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestParseSessionToken_LookupFailureFailsClosed(t *testing.T) {
	store := lookupStore(errors.New("db down"), false, nil)
	//nolint:exhaustruct // only the token and factor-lookup fields are read
	service := &LocalService{
		accounts:     store,
		totp:         store,
		jwtSecret:    []byte("secret"),
		accessExpiry: "1h",
	}
	token, err := service.mintAccessToken("user", aal2)
	require.NoError(t, err)

	_, _, err = service.parseSessionToken(t.Context(), token)
	require.Error(t, err)
}

func TestParseSessionToken_PasswordlessSkipsTOTP(t *testing.T) {
	store := lookupStore(nil, true, nil)
	//nolint:exhaustruct // only the token and factor-lookup fields are read
	service := &LocalService{
		accounts:     store,
		totp:         store,
		jwtSecret:    []byte("secret"),
		accessExpiry: "1h",
	}
	token, err := service.mintAccessToken("user", aal1)
	require.NoError(t, err)

	_, hasMFA, err := service.parseSessionToken(t.Context(), token)
	require.NoError(t, err)
	assert.False(t, hasMFA)

	store = lookupStore(nil, false, errors.New("db down"))
	service.accounts, service.totp = store, store
	_, _, err = service.parseSessionToken(t.Context(), token)
	require.Error(t, err)
}
