//nolint:testpackage // testing the token cache's clock
package pocketid

import (
	"errors"
	"fmt"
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
	pocketIDAddress  = "http://pocket-id"
	pocketIDResource = "https://id.example.com/api"
	personID         = "11111111-1111-4111-8111-111111111111"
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

func personBody() string {
	return `{"id":"` + personID + `","email":"me@example.com","emailVerified":true,` +
		`"userGroups":[{"name":"learningpaths"}]}`
}

func TestTokenIsFetchedOnceAndUsedAsBearer(t *testing.T) {
	var (
		tokenCalls                   int
		form                         url.Values
		user, pass, contentType      string
		adminAuth, adminKey, methods []string
	)
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	p := New(pocketIDAddress, pocketIDResource, "client-id", "client-secret",
		&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			methods = append(methods, r.Method+" "+r.URL.Path)
			switch r.URL.Path {
			case "/api/oidc/token":
				tokenCalls++
				raw, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				form, err = url.ParseQuery(string(raw))
				require.NoError(t, err)
				user, pass, _ = r.BasicAuth()
				contentType = r.Header.Get("Content-Type")
				return answer(http.StatusOK,
					`{"access_token":"access-1","expires_in":3600}`, r), nil
			case "/api/admin/users/" + personID:
				adminAuth = append(adminAuth, r.Header.Get("Authorization"))
				adminKey = append(adminKey, r.Header.Get("X-Api-Key"))
				return answer(http.StatusOK, personBody(), r), nil
			default:
				return answer(http.StatusNotFound, "", r), nil
			}
		})})
	p.now = func() time.Time { return now }

	for range 2 {
		who, err := p.Person(t.Context(), personID)
		require.NoError(t, err)
		assert.Equal(t, personID, who.ID)
		assert.Equal(t, "me@example.com", who.Email)
		assert.Equal(t, []string{"learningpaths"}, who.Groups)
	}
	assert.Equal(t, 1, tokenCalls)
	assert.Equal(t, []string{"Bearer access-1", "Bearer access-1"}, adminAuth)
	assert.Equal(t, []string{"", ""}, adminKey)
	assert.Equal(t, "client-id", user)
	assert.Equal(t, "client-secret", pass)
	assert.Equal(t, "application/x-www-form-urlencoded", contentType)
	assert.Equal(t, "client_credentials", form.Get("grant_type"))
	assert.Equal(t, pocketIDResource, form.Get("resource"))
	assert.Equal(t, "users:read", form.Get("scope"))
	assert.Equal(t, []string{
		"POST /api/oidc/token",
		"GET /api/admin/users/" + personID,
		"GET /api/admin/users/" + personID,
	}, methods)
}

func TestTokenIsRenewedBeforeItExpires(t *testing.T) {
	var tokenCalls int
	var adminAuth []string
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	p := New(pocketIDAddress, pocketIDResource, "client-id", "client-secret",
		&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/api/oidc/token":
				tokenCalls++
				if tokenCalls == 1 {
					return answer(http.StatusOK,
						`{"access_token":"access-1","expires_in":100}`, r), nil
				}
				return answer(http.StatusOK,
					`{"access_token":"access-2","expires_in":3600}`, r), nil
			case "/api/admin/users/" + personID:
				adminAuth = append(adminAuth, r.Header.Get("Authorization"))
				return answer(http.StatusOK, personBody(), r), nil
			default:
				return answer(http.StatusNotFound, "", r), nil
			}
		})})
	p.now = func() time.Time { return now }

	_, err := p.Person(t.Context(), personID)
	require.NoError(t, err)
	// The token lasts 100 seconds and is renewed 30 seconds before its end.
	now = now.Add(69 * time.Second)
	_, err = p.Person(t.Context(), personID)
	require.NoError(t, err)
	assert.Equal(t, 1, tokenCalls)
	now = now.Add(2 * time.Second)
	_, err = p.Person(t.Context(), personID)
	require.NoError(t, err)
	assert.Equal(t, 2, tokenCalls)
	assert.Equal(t, []string{
		"Bearer access-1", "Bearer access-1", "Bearer access-2",
	}, adminAuth)
}

func TestShortLivedTokenIsRenewedAtItsHalfLife(t *testing.T) {
	var tokenCalls int
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	p := New(pocketIDAddress, pocketIDResource, "client-id", "client-secret",
		&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/api/oidc/token" {
				tokenCalls++
				return answer(http.StatusOK,
					`{"access_token":"access","expires_in":20}`, r), nil
			}
			return answer(http.StatusOK, personBody(), r), nil
		})})
	p.now = func() time.Time { return now }

	_, err := p.Person(t.Context(), personID)
	require.NoError(t, err)
	// Under a minute, it is kept for half its life instead of 30 seconds.
	now = now.Add(9 * time.Second)
	_, err = p.Person(t.Context(), personID)
	require.NoError(t, err)
	assert.Equal(t, 1, tokenCalls)
	now = now.Add(2 * time.Second)
	_, err = p.Person(t.Context(), personID)
	require.NoError(t, err)
	assert.Equal(t, 2, tokenCalls)
}

func TestRefusedTokenIsReplacedOnce(t *testing.T) {
	var tokenCalls, userCalls int
	var adminAuth []string
	p := New(pocketIDAddress, pocketIDResource, "client-id", "client-secret",
		&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/api/oidc/token":
				tokenCalls++
				return answer(http.StatusOK,
					fmt.Sprintf(`{"access_token":"access-%d","expires_in":3600}`, tokenCalls),
					r), nil
			case "/api/admin/users/" + personID:
				userCalls++
				adminAuth = append(adminAuth, r.Header.Get("Authorization"))
				if userCalls == 1 {
					return answer(http.StatusUnauthorized, "", r), nil
				}
				return answer(http.StatusOK, personBody(), r), nil
			default:
				return answer(http.StatusNotFound, "", r), nil
			}
		})})

	who, err := p.Person(t.Context(), personID)
	require.NoError(t, err)
	assert.Equal(t, personID, who.ID)
	assert.Equal(t, 2, tokenCalls)
	assert.Equal(t, []string{"Bearer access-1", "Bearer access-2"}, adminAuth)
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
			p := New(pocketIDAddress, pocketIDResource, "client-id", "client-secret",
				&http.Client{Transport: tt.roundTrip})
			_, err := p.Person(t.Context(), personID)
			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestWithoutCredentialsItKnowsNobody(t *testing.T) {
	client := &http.Client{Transport: transport(
		func(*http.Request) (*http.Response, error) {
			panic("no request without credentials")
		},
	)}
	for _, p := range []*People{
		New("", pocketIDResource, "client-id", "client-secret", client),
		New(pocketIDAddress, "", "client-id", "client-secret", client),
		New(pocketIDAddress, pocketIDResource, "", "client-secret", client),
		New(pocketIDAddress, pocketIDResource, "client-id", "", client),
	} {
		_, err := p.Person(t.Context(), personID)
		require.ErrorIs(t, err, errNoCredentials)
	}
}

func TestAdminErrorsAndByEmail(t *testing.T) {
	t.Run("admin error", func(t *testing.T) {
		calls := 0
		p := New(pocketIDAddress, pocketIDResource, "client-id", "client-secret",
			&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/api/oidc/token" {
					return answer(http.StatusOK,
						`{"access_token":"a","expires_in":3600}`, r), nil
				}
				calls++
				if calls == 1 {
					return answer(http.StatusInternalServerError, "", r), nil
				}
				return answer(http.StatusUnauthorized, "", r), nil
			})})
		_, err := p.Person(t.Context(), personID)
		require.ErrorContains(t, err, "answered 500")
		_, err = p.Person(t.Context(), personID)
		require.ErrorContains(t, err, "answered 401")
	})

	t.Run("by email searches and reads the person", func(t *testing.T) {
		var search string
		p := New(pocketIDAddress, pocketIDResource, "client-id", "client-secret",
			&http.Client{Transport: transport(
				func(r *http.Request) (*http.Response, error) {
					switch r.URL.Path {
					case "/api/oidc/token":
						return answer(http.StatusOK,
							`{"access_token":"a","expires_in":3600}`, r), nil
					case "/api/admin/users":
						search = r.URL.Query().Get("search")
						return answer(http.StatusOK,
							`{"data":[{"id":"`+personID+`","email":"me@example.com"}]}`,
							r), nil
					case "/api/admin/users/" + personID:
						return answer(http.StatusOK, personBody(), r), nil
					default:
						return answer(http.StatusNotFound, "", r), nil
					}
				},
			)})
		who, err := p.ByEmail(t.Context(), "me@example.com")
		require.NoError(t, err)
		assert.Equal(t, personID, who.ID)
		assert.Equal(t, "me@example.com", search)
	})
}
