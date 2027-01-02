package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/clients/pocketidapi"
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

const proxyUserPath = "/api/admin/users/11111111-1111-4111-8111-111111111111"

type upstreamCall struct {
	method, path, auth string
}

func newProxy(
	roundTrip func(*http.Request) (*http.Response, error),
) *Proxy {
	client := &http.Client{Transport: transport(roundTrip)}
	source := pocketidapi.NewTokenSource(
		testAddress, testResource, "client-id", "client-secret", client,
	)
	upstream, err := url.Parse(testAddress)
	if err != nil {
		panic(err)
	}
	return NewProxy(source, upstream, client)
}

func serveProxy(proxy *Proxy, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	proxy.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestProxyHealth(t *testing.T) {
	proxy := newProxy(func(*http.Request) (*http.Response, error) {
		panic("health does not call Pocket ID")
	})
	rec := serveProxy(proxy, http.MethodGet, "http://proxy/healthz")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "ok", rec.Body.String())
}

func TestProxyForwardsOnlyAllowedReadsWithBearer(t *testing.T) {
	var tokenCalls int
	calls := []upstreamCall{}
	proxy := newProxy(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/oidc/token" {
			tokenCalls++
			return answer(http.StatusOK,
				`{"access_token":"access-1","expires_in":3600}`, r), nil
		}
		calls = append(calls, upstreamCall{
			method: r.Method, path: r.URL.RequestURI(), auth: r.Header.Get("Authorization"),
		})
		body := `{"id":"11111111-1111-4111-8111-111111111111"}`
		if strings.HasSuffix(r.URL.Path, "/sessions") {
			body = `[{"id":"session-1"}]`
		}
		res := answer(http.StatusOK, body, r)
		res.Header.Set("Content-Type", "application/json")
		res.Header.Set("X-Upstream", "yes")
		return res, nil
	})

	for _, path := range []string{proxyUserPath, proxyUserPath + "/sessions"} {
		rec := serveProxy(proxy, http.MethodGet, "http://proxy"+path)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "yes", rec.Header().Get("X-Upstream"))
	}
	require.Len(t, calls, 2)
	assert.Equal(t,
		upstreamCall{http.MethodGet, proxyUserPath, "Bearer access-1"}, calls[0])
	assert.Equal(t, upstreamCall{
		http.MethodGet, proxyUserPath + "/sessions", "Bearer access-1",
	}, calls[1])
	assert.Equal(t, 1, tokenCalls, "the token is cached")
}

func TestProxyRefreshesAndRetriesOnceOnUnauthorized(t *testing.T) {
	var tokenCalls, userCalls int
	var auth []string
	proxy := newProxy(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/oidc/token" {
			tokenCalls++
			return answer(http.StatusOK,
				fmt.Sprintf(`{"access_token":"access-%d","expires_in":3600}`, tokenCalls),
				r), nil
		}
		userCalls++
		auth = append(auth, r.Header.Get("Authorization"))
		if userCalls == 1 {
			return answer(http.StatusUnauthorized, "no", r), nil
		}
		return answer(http.StatusOK, `{"id":"user"}`, r), nil
	})

	rec := serveProxy(proxy, http.MethodGet, "http://proxy"+proxyUserPath)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, `{"id":"user"}`, rec.Body.String())
	assert.Equal(t, 2, tokenCalls)
	assert.Equal(t, []string{"Bearer access-1", "Bearer access-2"}, auth)
}

func TestProxyPassesThroughStillUnauthorized(t *testing.T) {
	var tokenCalls int
	proxy := newProxy(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/oidc/token" {
			tokenCalls++
			return answer(http.StatusOK, `{"access_token":"access","expires_in":3600}`, r), nil
		}
		return answer(http.StatusUnauthorized, "denied", r), nil
	})
	rec := serveProxy(proxy, http.MethodGet, "http://proxy"+proxyUserPath)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, "denied", rec.Body.String())
	assert.Equal(t, 2, tokenCalls)
}

func TestProxyRejectsEverythingElse(t *testing.T) {
	proxy := newProxy(func(*http.Request) (*http.Response, error) {
		panic("rejected requests never reach Pocket ID")
	})
	for _, tt := range []struct {
		method, path string
		want         int
	}{
		{http.MethodPost, proxyUserPath, http.StatusMethodNotAllowed},
		{http.MethodPut, proxyUserPath, http.StatusMethodNotAllowed},
		{http.MethodDelete, proxyUserPath + "/sessions", http.StatusMethodNotAllowed},
		{http.MethodGet, "/", http.StatusNotFound},
		{http.MethodGet, "/api/admin/users", http.StatusNotFound},
		{http.MethodGet, "/api/admin/users/1111/extra", http.StatusNotFound},
		{http.MethodGet, "/api/admin/users/1111/sessions/extra", http.StatusNotFound},
		{http.MethodGet, "/api/admin/groups", http.StatusNotFound},
		{http.MethodGet, "/api/admin/users/../groups", http.StatusNotFound},
		{http.MethodGet, "/api/admin/users/1111?search=x", http.StatusNotFound},
	} {
		rec := serveProxy(proxy, tt.method, "http://proxy"+tt.path)
		assert.Equal(t, tt.want, rec.Code, "%s %s", tt.method, tt.path)
	}
}

func TestProxyPassesThroughUpstreamErrorsAndFailsClosed(t *testing.T) {
	t.Run("not found", func(t *testing.T) {
		proxy := newProxy(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/api/oidc/token" {
				return answer(http.StatusOK,
					`{"access_token":"access","expires_in":3600}`, r), nil
			}
			return answer(http.StatusNotFound, "gone", r), nil
		})
		rec := serveProxy(proxy, http.MethodGet, "http://proxy"+proxyUserPath)
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "gone", rec.Body.String())
	})

	t.Run("token unavailable", func(t *testing.T) {
		proxy := newProxy(func(r *http.Request) (*http.Response, error) {
			return answer(http.StatusServiceUnavailable, "", r), nil
		})
		rec := serveProxy(proxy, http.MethodGet, "http://proxy"+proxyUserPath)
		assert.Equal(t, http.StatusBadGateway, rec.Code)
		assert.NotContains(t, rec.Body.String(), "client-secret")
	})

	t.Run("upstream unavailable", func(t *testing.T) {
		proxy := newProxy(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/api/oidc/token" {
				return answer(http.StatusOK,
					`{"access_token":"secret-token","expires_in":3600}`, r), nil
			}
			return nil, io.ErrUnexpectedEOF
		})
		rec := serveProxy(proxy, http.MethodGet, "http://proxy"+proxyUserPath)
		assert.Equal(t, http.StatusBadGateway, rec.Code)
		assert.NotContains(t, rec.Body.String(), "secret-token")
	})

	t.Run("missing credentials", func(t *testing.T) {
		client := &http.Client{Transport: transport(
			func(*http.Request) (*http.Response, error) {
				panic("no request without credentials")
			},
		)}
		upstream, err := url.Parse(testAddress)
		require.NoError(t, err)
		proxy := NewProxy(
			pocketidapi.NewTokenSource(testAddress, testResource, "", "", client),
			upstream, client,
		)
		rec := serveProxy(proxy, http.MethodGet, "http://proxy"+proxyUserPath)
		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})
}
