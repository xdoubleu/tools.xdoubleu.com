//nolint:testpackage // testing the token cache's clock
package pocketidapi

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testAddress  = "http://pocket-id"
	testResource = "https://id.example.com/api"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func answer(status int, body string, r *http.Request) *http.Response {
	return &http.Response{
		StatusCode: status, Request: r,
		Body:   io.NopCloser(strings.NewReader(body)),
		Header: http.Header{"Content-Type": {"application/json"}},
	}
}

func TestTokenIsFetchedWithItsOwnClientAndCached(t *testing.T) {
	var (
		calls                   int
		form                    url.Values
		user, pass, contentType string
	)
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	source := NewTokenSource(testAddress, testResource, "client-id", "client-secret",
		&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			calls++
			raw, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			form, err = url.ParseQuery(string(raw))
			require.NoError(t, err)
			user, pass, _ = r.BasicAuth()
			contentType = r.Header.Get("Content-Type")
			return answer(http.StatusOK,
				`{"access_token":"access-1","expires_in":3600}`, r), nil
		})})
	source.now = func() time.Time { return now }

	for range 2 {
		token, err := source.Token(t.Context())
		require.NoError(t, err)
		assert.Equal(t, "access-1", token)
	}
	assert.Equal(t, 1, calls)
	assert.Equal(t, "client-id", user)
	assert.Equal(t, "client-secret", pass)
	assert.Equal(t, "application/x-www-form-urlencoded", contentType)
	assert.Equal(t, "client_credentials", form.Get("grant_type"))
	assert.Equal(t, testResource, form.Get("resource"))
	assert.Equal(t, "users:read", form.Get("scope"))
}

func TestTokenIsRenewedBeforeItExpires(t *testing.T) {
	var calls int
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	source := NewTokenSource(testAddress, testResource, "client-id", "client-secret",
		&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return answer(http.StatusOK,
					`{"access_token":"access-1","expires_in":100}`, r), nil
			}
			return answer(http.StatusOK,
				`{"access_token":"access-2","expires_in":3600}`, r), nil
		})})
	source.now = func() time.Time { return now }

	token, err := source.Token(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "access-1", token)
	// The token lasts 100 seconds and is renewed 30 seconds before its end.
	now = now.Add(69 * time.Second)
	token, err = source.Token(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "access-1", token)
	assert.Equal(t, 1, calls)
	now = now.Add(2 * time.Second)
	token, err = source.Token(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "access-2", token)
	assert.Equal(t, 2, calls)
}

func TestShortLivedTokenIsRenewedAtItsHalfLife(t *testing.T) {
	var calls int
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	source := NewTokenSource(testAddress, testResource, "client-id", "client-secret",
		&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			calls++
			return answer(http.StatusOK,
				`{"access_token":"access","expires_in":20}`, r), nil
		})})
	source.now = func() time.Time { return now }

	_, err := source.Token(t.Context())
	require.NoError(t, err)
	now = now.Add(9 * time.Second)
	_, err = source.Token(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, calls)
	now = now.Add(2 * time.Second)
	_, err = source.Token(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 2, calls)
}

func TestForgetOnlyDropsThatToken(t *testing.T) {
	var calls int
	source := NewTokenSource(testAddress, testResource, "client-id", "client-secret",
		&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			calls++
			return answer(http.StatusOK, `{"access_token":"access","expires_in":3600}`, r), nil
		})})
	token, err := source.Token(t.Context())
	require.NoError(t, err)
	source.Forget("another")
	again, err := source.Token(t.Context())
	require.NoError(t, err)
	assert.Equal(t, token, again)
	assert.Equal(t, 1, calls)
	source.Forget(token)
	_, err = source.Token(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 2, calls)
}

func TestTokenErrorsAreReported(t *testing.T) {
	for name, tt := range map[string]struct {
		roundTrip transport
		want      string
	}{
		"status": {func(r *http.Request) (*http.Response, error) {
			return answer(http.StatusInternalServerError, "", r), nil
		}, "token answered 500"},
		"json": {func(r *http.Request) (*http.Response, error) {
			return answer(http.StatusOK, "not json", r), nil
		}, "pocket id token"},
		"no token": {func(r *http.Request) (*http.Response, error) {
			return answer(http.StatusOK, `{"expires_in":3600}`, r), nil
		}, "no token or expiry"},
		"no expiry": {func(r *http.Request) (*http.Response, error) {
			return answer(http.StatusOK, `{"access_token":"a","expires_in":0}`, r), nil
		}, "no token or expiry"},
		"transport": {func(*http.Request) (*http.Response, error) {
			return nil, errors.New("no route")
		}, "no route"},
	} {
		t.Run(name, func(t *testing.T) {
			source := NewTokenSource(testAddress, testResource, "client-id", "client-secret",
				&http.Client{Transport: tt.roundTrip})
			_, err := source.Token(t.Context())
			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestWithoutCredentialsNoToken(t *testing.T) {
	client := &http.Client{Transport: transport(
		func(*http.Request) (*http.Response, error) {
			panic("no request without credentials")
		},
	)}
	for _, source := range []*Source{
		NewTokenSource("", testResource, "client-id", "client-secret", client),
		NewTokenSource(testAddress, "", "client-id", "client-secret", client),
		NewTokenSource(testAddress, testResource, "", "client-secret", client),
		NewTokenSource(testAddress, testResource, "client-id", "", client),
	} {
		_, err := source.Token(t.Context())
		require.ErrorIs(t, err, ErrNoCredentials)
	}
}
