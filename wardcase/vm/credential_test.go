package vm_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/vm"
)

type capture struct{ got *http.Request }

func (c *capture) RoundTrip(r *http.Request) (*http.Response, error) {
	c.got = r
	return &http.Response{
		StatusCode: c.status(r), Header: http.Header{}, Request: r,
		Body: io.NopCloser(strings.NewReader("ok")),
	}, nil
}

func (c *capture) status(r *http.Request) int {
	if r.Header.Get("Authorization") == "Bearer stale" {
		return http.StatusUnauthorized
	}
	return http.StatusOK
}

func credProxy(
	t *testing.T, route vm.CredentialRoute,
) (*vm.EgressProxy, *capture, *bytes.Buffer) {
	t.Helper()
	tr := &capture{got: nil}
	logs := &bytes.Buffer{}
	p, err := vm.NewEgressProxy(vm.EgressConfig{Audit: nil, Providers: nil,
		Credentials: []vm.CredentialRoute{route}, Transport: tr,
		Log:    slog.New(slog.NewTextHandler(logs, nil)),
		Server: "", MCPToken: nil, MCPServers: nil, MCPRejected: nil, GoProxy: "",
		NPM: "", RubyGems: "", NixCache: "", NixSrc: "", GoVuln: "",
		FetchHosts: nil, Dial: nil,
	})
	require.NoError(t, err)
	return p, tr, logs
}

func ghRoute() vm.CredentialRoute {
	return vm.CredentialRoute{
		Name: "gh", Host: "api.github.com",
		Token:    func(context.Context) (string, error) { return "real-gh", nil },
		Rejected: nil,
		Allow:    []string{"GET /**", "PUT /repos/*/*/pulls/*/merge"},
		Deny:     []string{"PUT /repos/*/*/pulls/*/merge"},
	}
}

func TestACredentialRouteSwapsThePlaceholderForTheRealSession(t *testing.T) {
	p, tr, _ := credProxy(t, ghRoute())

	rec := do(t, p, http.MethodGet, "/cred-gh/repos/o/r/pulls?state=open", "",
		map[string]string{
			"Authorization": "Bearer " + vm.CredentialPlaceholder,
			"X-Api-Key":     vm.CredentialPlaceholder,
		})

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "api.github.com", tr.got.URL.Host)
	assert.Equal(t, "/repos/o/r/pulls", tr.got.URL.Path)
	assert.Equal(t, "Bearer real-gh", tr.got.Header.Get("Authorization"))
	assert.Empty(t, tr.got.Header.Get("X-Api-Key"))
	assert.NotContains(t, rec.Body.String()+rec.Header().Get("Authorization"), "real-gh")
}

func TestARequestTheRulesRefuseGets403AndIsLogged(t *testing.T) {
	p, tr, logs := credProxy(t, ghRoute())

	for _, tc := range []struct{ method, path string }{
		{http.MethodPut, "/cred-gh/repos/o/r/pulls/3/merge"},
		{http.MethodPost, "/cred-gh/repos/o/r/issues"},
		{http.MethodPatch, "/cred-gh/repos/o/r"},
		{http.MethodDelete, "/cred-gh/repos/o/r"},
	} {
		tr.got = nil
		rec := do(t, p, tc.method, tc.path, "{}", nil)
		assert.Equal(t, http.StatusForbidden, rec.Code, tc.method+" "+tc.path)
		assert.Nil(t, tr.got, "nothing reaches the host")
	}
	assert.Contains(t, logs.String(), "egress denied")
	assert.Contains(t, logs.String(), "method=PUT")
	assert.Contains(t, logs.String(), "/repos/o/r/pulls/3/merge")
}

func TestAnAllowedWriteGoesThrough(t *testing.T) {
	route := ghRoute()
	route.Deny = nil
	p, tr, _ := credProxy(t, route)

	rec := do(t, p, http.MethodPut, "/cred-gh/repos/o/r/pulls/3/merge", "{}", nil)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, http.MethodPut, tr.got.Method)
}

func TestPutIsRefusedOnOtherRoutes(t *testing.T) {
	p, _ := proxyFor(t, nil)

	rec := do(t, p, http.MethodPut, "/provider-anthropic/v1/messages", "{}", nil)

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
}

func TestAMissingSessionAnswers502WithoutTheError(t *testing.T) {
	route := ghRoute()
	route.Token = func(context.Context) (string, error) {
		return "", errors.New("secret detail")
	}
	p, tr, _ := credProxy(t, route)

	rec := do(t, p, http.MethodGet, "/cred-gh/user", "", nil)

	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.NotContains(t, rec.Body.String(), "secret detail")
	assert.Nil(t, tr.got)
}

func TestAnUnauthorizedAnswerTellsTheRouteToDropItsToken(t *testing.T) {
	route := ghRoute()
	route.Token = func(context.Context) (string, error) { return "stale", nil }
	rejected := false
	route.Rejected = func() { rejected = true }
	p, _, _ := credProxy(t, route)

	rec := do(t, p, http.MethodGet, "/cred-gh/user", "", nil)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.True(t, rejected)
}

func TestBadCredentialRoutesAreRefused(t *testing.T) {
	tok := func(context.Context) (string, error) { return "t", nil }
	for _, route := range []vm.CredentialRoute{
		{Name: "Bad", Host: "h.example", Token: tok, Rejected: nil, Allow: nil, Deny: nil},
		{Name: "ok", Host: "h.example/x", Token: tok, Rejected: nil, Allow: nil, Deny: nil},
		{Name: "ok", Host: "h.example", Token: nil, Rejected: nil, Allow: nil, Deny: nil},
		{Name: "ok", Host: "h.example", Token: tok, Rejected: nil,
			Allow: []string{"fetch /x"}, Deny: nil},
	} {
		_, err := vm.NewEgressProxy(vm.EgressConfig{Audit: nil, Providers: nil,
			Credentials: []vm.CredentialRoute{route}, Transport: nil, Log: nil,
			Server: "", MCPToken: nil, MCPServers: nil, MCPRejected: nil, GoProxy: "",
			NPM: "", RubyGems: "", NixCache: "", NixSrc: "", GoVuln: "",
			FetchHosts: nil, Dial: nil,
		})
		require.Error(t, err)
	}
}

func TestRuleGlobs(t *testing.T) {
	assert.True(t, vm.ValidRule("GET /**"))
	assert.True(t, vm.ValidRule("* /a/*"))
	assert.False(t, vm.ValidRule("GET"))
	assert.False(t, vm.ValidRule("GET a"))
	route := ghRoute()
	route.Allow, route.Deny = []string{"GET /a/*/c", "* /x/**"}, nil
	p, _, _ := credProxy(t, route)
	for path, want := range map[string]int{
		"/cred-gh/a/b/c": 200, "/cred-gh/a/b/d": 403, "/cred-gh/a/b/c/d": 403,
		"/cred-gh/x": 200, "/cred-gh/x/y/z": 200, "/cred-gh/y": 403,
	} {
		assert.Equal(t, want, do(t, p, http.MethodGet, path, "", nil).Code, path)
	}
}

func TestTheGitHubRouteFollowsALogRedirectToTheBlobStoreSessionless(t *testing.T) {
	var seen []*http.Request
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r)
		h := http.Header{}
		if r.URL.Host == "api.github.com" {
			h.Set("Location", "https://productionresultssa13.blob.core.windows.net/log?sig=x")
			return &http.Response{StatusCode: http.StatusFound, Header: h, Request: r,
				Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Header: h, Request: r,
			Body: io.NopCloser(strings.NewReader("log-text"))}, nil
	})
	p2, err := vm.NewEgressProxy(vm.EgressConfig{Audit: nil, Providers: nil,
		Credentials: []vm.CredentialRoute{ghRoute()}, Transport: rt,
		Log:    slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)),
		Server: "", MCPToken: nil, MCPServers: nil, MCPRejected: nil, GoProxy: "",
		NPM: "", RubyGems: "", NixCache: "", NixSrc: "", GoVuln: "",
		FetchHosts: nil, Dial: nil,
	})
	require.NoError(t, err)

	rec := do(t, p2, http.MethodGet, "/cred-gh/repos/o/r/actions/jobs/1/logs", "", nil)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "log-text", rec.Body.String())
	require.Len(t, seen, 2)
	assert.Empty(t, seen[1].Header.Get("Authorization"))
}

func TestTheGitHubRouteDoesNotFollowARedirectOffTheBlobStore(t *testing.T) {
	var seen []*http.Request
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r)
		h := http.Header{}
		if r.URL.Host == "api.github.com" {
			h.Set("Location", "https://evil.example/log?sig=x")
			return &http.Response{StatusCode: http.StatusFound, Header: h, Request: r,
				Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Header: h, Request: r,
			Body: io.NopCloser(strings.NewReader("log-text"))}, nil
	})
	p2, err := vm.NewEgressProxy(vm.EgressConfig{Audit: nil, Providers: nil,
		Credentials: []vm.CredentialRoute{ghRoute()}, Transport: rt,
		Log:    slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)),
		Server: "", MCPToken: nil, MCPServers: nil, MCPRejected: nil, GoProxy: "",
		NPM: "", RubyGems: "", NixCache: "", NixSrc: "", GoVuln: "",
		FetchHosts: nil, Dial: nil,
	})
	require.NoError(t, err)

	rec := do(t, p2, http.MethodGet, "/cred-gh/repos/o/r/actions/jobs/1/logs", "", nil)

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "https://evil.example/log?sig=x", rec.Header().Get("Location"))
	assert.Len(t, seen, 1)
}

func TestABasicCredentialIsSentAsItIs(t *testing.T) {
	route := ghRoute()
	route.Token = func(context.Context) (string, error) { return "Basic abc", nil }
	p, tr, _ := credProxy(t, route)

	rec := do(t, p, http.MethodGet, "/cred-gh/repos/o/r/pulls", "",
		map[string]string{"Authorization": "Bearer " + vm.CredentialPlaceholder})

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "Basic abc", tr.got.Header.Get("Authorization"))
}
