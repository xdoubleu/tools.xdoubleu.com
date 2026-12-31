//nolint:testpackage // testing the fake HTTP transport
package pocketid

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/identity/pocketidapi"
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

func newPeople(roundTrip transport) *People {
	return New(pocketIDAddress, pocketIDResource, "client-id", "client-secret",
		&http.Client{Transport: roundTrip})
}

func TestTokenIsFetchedOnceAndUsedAsBearer(t *testing.T) {
	var (
		tokenCalls              int
		form                    url.Values
		user, pass, contentType string
		adminAuth, adminKey     []string
	)
	p := newPeople(func(r *http.Request) (*http.Response, error) {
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
	})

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
}

func TestRefusedTokenIsReplacedOnce(t *testing.T) {
	var tokenCalls, userCalls int
	var adminAuth []string
	p := newPeople(func(r *http.Request) (*http.Response, error) {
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
	})

	who, err := p.Person(t.Context(), personID)
	require.NoError(t, err)
	assert.Equal(t, personID, who.ID)
	assert.Equal(t, 2, tokenCalls)
	assert.Equal(t, []string{"Bearer access-1", "Bearer access-2"}, adminAuth)
}

func TestTokenErrorsAreReported(t *testing.T) {
	p := newPeople(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/oidc/token" {
			return answer(http.StatusInternalServerError, "", r), nil
		}
		t.Fatal("admin api called without a token")
		return nil, errors.New("unreachable")
	})
	_, err := p.Person(t.Context(), personID)
	require.ErrorContains(t, err, "token answered 500")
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
		require.ErrorIs(t, err, pocketidapi.ErrNoCredentials)
	}
}

func TestAdminErrorsAndByEmail(t *testing.T) {
	t.Run("admin error", func(t *testing.T) {
		calls := 0
		p := newPeople(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/api/oidc/token" {
				return answer(http.StatusOK,
					`{"access_token":"a","expires_in":3600}`, r), nil
			}
			calls++
			if calls == 1 {
				return answer(http.StatusInternalServerError, "", r), nil
			}
			return answer(http.StatusUnauthorized, "", r), nil
		})
		_, err := p.Person(t.Context(), personID)
		require.ErrorContains(t, err, "answered 500")
		_, err = p.Person(t.Context(), personID)
		require.ErrorContains(t, err, "answered 401")
	})

	t.Run("by email searches and reads the person", func(t *testing.T) {
		var search string
		p := newPeople(func(r *http.Request) (*http.Response, error) {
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
		})
		who, err := p.ByEmail(t.Context(), "me@example.com")
		require.NoError(t, err)
		assert.Equal(t, personID, who.ID)
		assert.Equal(t, "me@example.com", search)
	})
}
