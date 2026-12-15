package vm_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/vm"
)

// upstream records what reached it and answers 200 "up".
type upstream struct {
	srv  *httptest.Server
	got  *http.Request
	body string
	// status, when set, is the status answered.
	status int
}

func newUpstream(t *testing.T) *upstream {
	t.Helper()
	u := &upstream{srv: nil, got: nil, body: "", status: 0}
	handler := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		u.got, u.body = r.Clone(context.Background()), string(b)
		w.Header().Set("Set-Cookie", "planted=1")
		w.Header().Set("X-Seen", "yes")
		if u.status != 0 {
			w.WriteHeader(u.status)
		}
		_, _ = io.WriteString(w, "up")
	}
	u.srv = httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(u.srv.Close)
	return u
}

func proxyFor(
	t *testing.T,
	mutate func(*vm.EgressConfig),
) (*vm.EgressProxy, *upstream) {
	t.Helper()
	up := newUpstream(t)
	cfg := vm.EgressConfig{
		Audit:       nil,
		Credentials: nil,
		FetchHosts:  nil, Dial: nil,
		Server:   up.srv.URL,
		MCPToken: func(context.Context) (string, error) { return "mcp-token", nil },
		Providers: []vm.ProviderRoute{
			{Name: "anthropic", Kind: vm.ProviderAnthropic, URL: up.srv.URL,
				Key: nil, KeyHeader: ""},
			{Name: "openrouter", Kind: vm.ProviderOpenAICompatible,
				URL: up.srv.URL + "/api", KeyHeader: "",
				Key: func() (string, error) { return "real-or-key", nil }},
		},
		MCPServers: []vm.MCPServer{{
			Name: "posthog", URL: up.srv.URL + "/mcp",
			Token:    func(context.Context) (string, error) { return "real-ph-key", nil },
			Rejected: nil,
		}},
		MCPRejected: nil,
		Transport:   nil,
		GoProxy:     "", NPM: "", RubyGems: "", NixCache: "", NixSrc: "", GoVuln: "",
		Log: nil,
	}
	if mutate != nil {
		mutate(&cfg)
	}
	p, err := vm.NewEgressProxy(cfg)
	require.NoError(t, err)
	return p, up
}

func do(
	t *testing.T,
	p http.Handler,
	method, target, body string,
	hdr map[string]string,
) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	return rec
}

func TestAnthropicTrafficPassesThroughWithTheVMsOwnCredential(t *testing.T) {
	p, up := proxyFor(t, nil)

	rec := do(t, p, http.MethodPost, "/provider-anthropic/v1/messages?beta=1", `{"a":1}`,
		map[string]string{
			"Authorization":       "Bearer vm-setup-token",
			"Anthropic-Version":   "2023-06-01",
			"Cookie":              "session=secret",
			"Proxy-Authorization": "x",
		})

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "up", rec.Body.String())
	assert.Equal(t, "/v1/messages", up.got.URL.Path)
	assert.Equal(t, "beta=1", up.got.URL.RawQuery)
	assert.Equal(t, `{"a":1}`, up.body)
	assert.Equal(t, "Bearer vm-setup-token", up.got.Header.Get("Authorization"))
	assert.Equal(t, "2023-06-01", up.got.Header.Get("Anthropic-Version"))
	assert.Empty(t, up.got.Header.Get("Cookie"))
	assert.Empty(t, up.got.Header.Get("Proxy-Authorization"))
	assert.Equal(t, "yes", rec.Header().Get("X-Seen"))
	assert.Empty(t, rec.Header().Get("Set-Cookie"), "an upstream cannot plant a cookie")
}

func TestOpenRouterGetsTheRealKeyInPlaceOfTheVMsPlaceholder(t *testing.T) {
	p, up := proxyFor(t, nil)

	rec := do(t, p, http.MethodPost, "/provider-openrouter/v1/chat/completions", "{}",
		map[string]string{
			"Authorization": "Bearer replaced-by-the-host-proxy",
			"X-Api-Key":     "also-a-placeholder",
		})

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/api/v1/chat/completions", up.got.URL.Path)
	assert.Equal(t, "Bearer real-or-key", up.got.Header.Get("Authorization"))
	assert.Empty(t, up.got.Header.Get("X-Api-Key"))
}

func TestTheBoardGetsTheJobsTokenOnItsOneEndpoint(t *testing.T) {
	p, up := proxyFor(t, nil)

	rec := do(t, p, http.MethodPost, "/mcp", `{"jsonrpc":"2.0"}`,
		map[string]string{"Authorization": "Bearer from-the-vm"})
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/apps/mcp", up.got.URL.Path)
	assert.Equal(t, "Bearer mcp-token", up.got.Header.Get("Authorization"))
	assert.Equal(t, `{"jsonrpc":"2.0"}`, up.body)

	up.got = nil
	for _, p2 := range []string{"/mcp/", "/mcp/other", "/mcpx"} {
		rec = do(t, p, http.MethodPost, p2, "{}", nil)
		assert.Equal(t, http.StatusForbidden, rec.Code, p2)
	}
	assert.Nil(t, up.got, "nothing else reached the board")
}

func TestEverythingElseIsRefusedAndNeverReachesAnUpstream(t *testing.T) {
	p, up := proxyFor(t, nil)

	for _, target := range []string{
		"/", "/other", "/provider-anthropic", "/provider-openrouterx/v1", "/v1/messages",
	} {
		rec := do(t, p, http.MethodGet, target, "", nil)
		assert.Equal(t, http.StatusForbidden, rec.Code, target)
	}
	for _, m := range []string{http.MethodPut, http.MethodPatch} {
		assert.Equal(t, http.StatusMethodNotAllowed,
			do(t, p, m, "/provider-anthropic/v1/messages", "", nil).Code, m)
	}
	assert.Nil(t, up.got)
}

func TestAPathThatClimbsOutOfItsRouteIsRefused(t *testing.T) {
	p, up := proxyFor(t, nil)

	for _, target := range []string{
		"/provider-anthropic/../provider-openrouter/v1",
		"/provider-anthropic/v1/../../x", "/provider-openrouter/%2e%2e/x",
		"/provider-anthropic/v1%2fmessages",
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.URL = &url.URL{Path: target}
		if strings.Contains(target, "%") {
			req.URL.Path, _ = url.PathUnescape(target)
			req.URL.RawPath = target
		}
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code, target)
	}
	assert.Nil(t, up.got)
}

func TestARouteWithoutItsCredentialSourceIsLeftOut(t *testing.T) {
	p, up := proxyFor(t, func(c *vm.EgressConfig) {
		c.Providers = c.Providers[:1]
		c.MCPToken = nil
	})
	assert.Equal(t, http.StatusForbidden,
		do(t, p, http.MethodPost, "/provider-openrouter/v1/x", "{}", nil).Code)
	assert.Equal(t, http.StatusForbidden,
		do(t, p, http.MethodPost, "/mcp", "{}", nil).Code)
	assert.Equal(t, http.StatusOK,
		do(t, p, http.MethodPost, "/provider-anthropic/v1/x", "{}", nil).Code)
	assert.NotNil(t, up.got)
}

func TestACredentialThatCannotBeFetchedFailsTheRequestWithoutLeakingWhy(t *testing.T) {
	p, up := proxyFor(t, func(c *vm.EgressConfig) {
		c.MCPToken = func(context.Context) (string, error) {
			return "", errors.New("secret detail: client-secret-123")
		}
		c.Providers[1].Key = func() (string, error) { return "", errors.New("no key") }
	})
	for _, target := range []string{"/mcp", "/provider-openrouter/v1/x"} {
		rec := do(t, p, http.MethodPost, target, "{}", nil)
		assert.Equal(t, http.StatusBadGateway, rec.Code, target)
		assert.NotContains(t, rec.Body.String(), "secret")
	}
	assert.Nil(t, up.got, "no request goes out without its credential")
}

func TestAnUpstreamThatIsDownIsAGenericBadGateway(t *testing.T) {
	p, _ := proxyFor(t, func(c *vm.EgressConfig) {
		c.Providers[0].URL = "http://127.0.0.1:1" // nothing listens
	})
	rec := do(t, p, http.MethodPost, "/provider-anthropic/v1/messages", "{}",
		map[string]string{"Authorization": "Bearer tok"})
	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.NotContains(t, rec.Body.String(), "127.0.0.1")
	assert.NotContains(t, rec.Body.String(), "tok")
}

func TestResponsesStreamAsTheyArrive(t *testing.T) {
	release := make(chan struct{})
	events := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: one\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-release
		_, _ = io.WriteString(w, "data: two\n\n")
	}
	up := httptest.NewServer(http.HandlerFunc(events))
	defer up.Close()
	p, err := vm.NewEgressProxy(vm.EgressConfig{
		Audit: nil,
		Providers: []vm.ProviderRoute{{
			Name: "anthropic", Kind: vm.ProviderAnthropic, URL: up.URL, Key: nil,
			KeyHeader: "",
		}},
		Credentials: nil,
		FetchHosts:  nil, Dial: nil,
		Server: "", MCPToken: nil, MCPServers: nil,
		MCPRejected: nil,
		Transport:   nil, GoProxy: "", NPM: "", RubyGems: "", NixCache: "", NixSrc: "",
		GoVuln: "",
		Log:    nil,
	})
	require.NoError(t, err)
	front := httptest.NewServer(p)
	defer front.Close()

	resp, err := http.Post(front.URL+"/provider-anthropic/v1/messages", "application/json",
		strings.NewReader("{}"))
	require.NoError(t, err)
	defer resp.Body.Close()
	first := make([]byte, len("data: one\n\n"))
	_, err = io.ReadFull(resp.Body, first)
	require.NoError(t, err, "the first event arrives while the upstream is still open")
	assert.Equal(t, "data: one\n\n", string(first))
	close(release)
	rest, _ := io.ReadAll(resp.Body)
	assert.Equal(t, "data: two\n\n", string(rest))
}

func TestABadUpstreamBaseIsRejectedWhenBuildingTheProxy(t *testing.T) {
	_, err := vm.NewEgressProxy(vm.EgressConfig{
		Audit: nil,
		Providers: []vm.ProviderRoute{{
			Name: "anthropic", Kind: vm.ProviderAnthropic, URL: "not a url", Key: nil,
			KeyHeader: "",
		}},
		Credentials: nil,
		FetchHosts:  nil, Dial: nil,
		Server: "", MCPToken: nil, MCPServers: nil,
		MCPRejected: nil,
		Transport:   nil, GoProxy: "",
		NPM: "", RubyGems: "", NixCache: "", NixSrc: "", GoVuln: "", Log: nil,
	})
	require.ErrorContains(t, err, "bad upstream")
}

func TestListenRefusesAnythingButAJobGateway(t *testing.T) {
	p, _ := proxyFor(t, nil)
	for _, gw := range []string{
		"0.0.0.0", "::", "", "127.0.0.1", "::1", "224.0.0.1", "nope",
	} {
		stop, addr, err := p.Listen(gw, 0)
		require.Error(t, err, gw)
		assert.Nil(t, stop)
		assert.Empty(t, addr)
	}
}

func TestListenServesOnTheGivenAddressOnly(t *testing.T) {
	gateway := firstNonLoopbackIPv4(t)
	p, up := proxyFor(t, nil)

	stop, addr, err := p.Listen(gateway, 0)
	require.NoError(t, err)
	host, _, err := net.SplitHostPort(addr)
	require.NoError(t, err)
	assert.Equal(t, gateway, host)

	resp, err := http.Post("http://"+addr+"/provider-anthropic/v1/messages",
		"application/json",
		strings.NewReader("{}"))
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "/v1/messages", up.got.URL.Path)

	stop()
	_, err = http.Post("http://"+addr+"/provider-anthropic/v1/messages",
		"application/json",
		strings.NewReader("{}"))
	require.Error(t, err, "stopped")
}

func TestListenFailsWhenTheAddressIsNotThisHosts(t *testing.T) {
	p, _ := proxyFor(t, nil)
	_, _, err := p.Listen("203.0.113.9", 0) // TEST-NET-3, never local
	require.ErrorContains(t, err, "egress proxy")
}

func firstNonLoopbackIPv4(t *testing.T) string {
	t.Helper()
	addrs, err := net.InterfaceAddrs()
	require.NoError(t, err)
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil && !ipn.IP.IsLoopback() {
			return ipn.IP.String()
		}
	}
	t.Skip("no non-loopback IPv4 address on this host")
	return ""
}

func TestTheHostInARequestNeverChoosesTheDestination(t *testing.T) {
	p, up := proxyFor(t, nil)

	rec := do(t, p, http.MethodGet,
		"http://evil.example/provider-anthropic/v1/models", "", nil)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/v1/models", up.got.URL.Path)
	assert.NotContains(t, up.got.Host, "evil")
}

func TestRegistriesAreReadOnlyRoutesToTheirFixedUpstreams(t *testing.T) {
	p, up := proxyFor(t, func(c *vm.EgressConfig) {
		c.GoProxy = c.Providers[0].URL + "/gomod"
		c.NPM = c.Providers[0].URL + "/npmreg"
		c.RubyGems = c.Providers[0].URL + "/gems"
		c.NixCache = c.Providers[0].URL + "/binarycache"
		c.NixSrc = c.Providers[0].URL + "/codeload"
		c.GoVuln = c.Providers[0].URL + "/vulndb"
	})

	for _, tc := range []struct{ target, upstream string }{
		{"/goproxy/github.com/x/@v/list", "/gomod/github.com/x/@v/list"},
		{"/npm/left-pad", "/npmreg/left-pad"},
		{"/rubygems/versions", "/gems/versions"},
		{"/nixcache/nix-cache-info", "/binarycache/nix-cache-info"},
		{"/nixsrc/NixOS/nixpkgs/tar.gz/abc", "/codeload/NixOS/nixpkgs/tar.gz/abc"},
		{"/govuln/index/db.json", "/vulndb/index/db.json"},
	} {
		for _, m := range []string{http.MethodGet, http.MethodHead} {
			up.got = nil
			rec := do(t, p, m, tc.target, "", map[string]string{"Authorization": "Bearer x"})
			require.Equal(t, http.StatusOK, rec.Code, tc.target)
			assert.Equal(t, tc.upstream, up.got.URL.Path)
		}
		up.got = nil
		for _, m := range []string{http.MethodPost, http.MethodDelete} {
			rec := do(t, p, m, tc.target, "{}", nil)
			assert.Equal(t, http.StatusMethodNotAllowed, rec.Code, m+tc.target)
		}
		assert.Nil(t, up.got, "a write never reaches a registry")
	}
}

func TestNPMScopedPackagesKeepTheirEncodedSlash(t *testing.T) {
	p, up := proxyFor(t, func(c *vm.EgressConfig) {
		c.NPM = c.Providers[0].URL + "/npmreg"
	})

	rec := do(t, p, http.MethodGet, "/npm/@types%2fnode", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/npmreg/@types%2fnode", up.got.URL.EscapedPath())
	assert.Equal(t, "/npmreg/@types/node", up.got.URL.Path)

	for _, target := range []string{
		"/npm/..%2fx", "/npm/%2e%2e/x", "/npm/@types%2f..", "/npm/a%40b%2fc",
		"/provider-anthropic/v1%2fmessages",
	} {
		up.got = nil
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.URL = &url.URL{Path: target}
		req.URL.Path, _ = url.PathUnescape(target)
		req.URL.RawPath = target
		got := httptest.NewRecorder()
		p.ServeHTTP(got, req)
		assert.Equal(t, http.StatusBadRequest, got.Code, target)
		assert.Nil(t, up.got, target)
	}
}

func TestAConfiguredMCPServerGetsItsTokenOnItsOneEndpoint(t *testing.T) {
	p, up := proxyFor(t, nil)

	rec := do(t, p, http.MethodPost, "/mcp-posthog", `{"jsonrpc":"2.0"}`,
		map[string]string{"Authorization": "Bearer from-the-vm"})

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/mcp", up.got.URL.Path)
	assert.Equal(t, "Bearer real-ph-key", up.got.Header.Get("Authorization"))
	others := []string{"/mcp-posthog/", "/mcp-posthog/api/projects", "/mcp-posthogx"}
	for _, other := range others {
		assert.Equal(t, http.StatusForbidden,
			do(t, p, http.MethodPost, other, "{}", nil).Code, other)
	}
}

func TestWithoutAnMCPServerThereIsNoRouteForIt(t *testing.T) {
	p, _ := proxyFor(t, func(c *vm.EgressConfig) { c.MCPServers = nil })

	assert.Equal(t, http.StatusForbidden,
		do(t, p, http.MethodPost, "/mcp-posthog", "{}", nil).Code)
}

func TestAnMCPServerAnswering401TellsItsOwner(t *testing.T) {
	rejected := 0
	p, up := proxyFor(t, func(c *vm.EgressConfig) {
		c.MCPServers[0].Rejected = func() { rejected++ }
	})
	up.status = http.StatusUnauthorized

	do(t, p, http.MethodPost, "/mcp-posthog", "{}", nil)

	assert.Equal(t, 1, rejected)
}

func TestABadMCPServerIsRefusedWhenBuildingTheProxy(t *testing.T) {
	token := func(context.Context) (string, error) { return "t", nil }
	for _, srv := range []vm.MCPServer{
		{Name: "tools-apps", URL: "https://x.example/mcp", Token: token, Rejected: nil},
		{Name: "Bad Name", URL: "https://x.example/mcp", Token: token, Rejected: nil},
		{Name: "ok", URL: "https://x.example/mcp", Token: nil, Rejected: nil},
		{Name: "ok", URL: "not a url", Token: token, Rejected: nil},
	} {
		_, err := vm.NewEgressProxy(vm.EgressConfig{Audit: nil, Providers: nil,
			Credentials: nil,
			FetchHosts:  nil, Dial: nil,
			MCPServers: []vm.MCPServer{srv}, Server: "", MCPToken: nil, MCPRejected: nil,
			Transport: nil, GoProxy: "", NPM: "", RubyGems: "", NixCache: "", NixSrc: "",
			GoVuln: "",
			Log:    nil,
		})
		assert.Error(t, err, srv.Name)
	}
}

func TestAnOpenAICompatibleProviderGetsTheHostsKeyNotThePlaceholder(t *testing.T) {
	p, up := proxyFor(t, func(c *vm.EgressConfig) {
		c.Providers = append(c.Providers, vm.ProviderRoute{
			Name: "openai", Kind: vm.ProviderOpenAICompatible, URL: up2(c),
			Key: func() (string, error) { return "real-oa-key", nil }, KeyHeader: "",
		})
	})

	rec := do(t, p, http.MethodPost, "/provider-openai/v1/responses", `{}`,
		map[string]string{"Authorization": "Bearer replaced-by-the-host-proxy"})

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/v1/responses", up.got.URL.Path)
	assert.Equal(t, "Bearer real-oa-key", up.got.Header.Get("Authorization"))
}

func TestAProviderOutsideTheRunHasNoRoute(t *testing.T) {
	p, _ := proxyFor(t, nil)
	rec := do(t, p, http.MethodPost, "/provider-openai/v1/responses", `{}`, nil)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	rec = do(t, p, http.MethodPost, "/openai/v1/responses", `{}`, nil)
	assert.Equal(t, http.StatusForbidden, rec.Code, "the fixed routes are gone")
}

func TestAKeyHeaderProviderGetsTheHostsKeyInThatHeader(t *testing.T) {
	p, up := proxyFor(t, func(c *vm.EgressConfig) {
		c.Providers = append(c.Providers, vm.ProviderRoute{
			Name: "gemini", Kind: vm.ProviderOpenAICompatible, URL: up2(c),
			Key:       func() (string, error) { return "real-g-key", nil },
			KeyHeader: vm.GeminiKeyHeader,
		})
	})

	rec := do(t, p, http.MethodPost,
		"/provider-gemini/v1beta/models/m:generateContent", `{}`,
		map[string]string{
			"X-Goog-Api-Key": "replaced-by-the-host-proxy",
			"Authorization":  "Bearer replaced-by-the-host-proxy",
		})

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/v1beta/models/m:generateContent", up.got.URL.Path)
	assert.Equal(t, "real-g-key", up.got.Header.Get("X-Goog-Api-Key"))
	assert.Empty(t, up.got.Header.Get("Authorization"))
}

func TestAnEmptyProviderKeyIsUnavailable(t *testing.T) {
	p, _ := proxyFor(t, func(c *vm.EgressConfig) {
		c.Providers[1].Key = func() (string, error) { return "", nil }
	})
	rec := do(t, p, http.MethodPost, "/provider-openrouter/v1/x", `{}`, nil)
	assert.Equal(t, http.StatusBadGateway, rec.Code)
}

// up2 is the upstream the first provider already points at.
func up2(c *vm.EgressConfig) string { return c.Providers[0].URL }

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestTheGoProxyZipRedirectIsFollowedAtTheProxyOnlyForItsBlobStore(t *testing.T) {
	var fetched []string
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		h := http.Header{}
		if r.URL.Path == "/mod.zip" {
			h.Set("Location", r.URL.Query().Get("to"))
			return &http.Response{
				StatusCode: http.StatusFound, Header: h, Request: r,
				Body: io.NopCloser(strings.NewReader("")),
			}, nil
		}
		fetched = append(fetched, r.URL.Host)
		h.Set("Set-Cookie", "x=1")
		return &http.Response{
			StatusCode: http.StatusOK, Header: h, Request: r,
			Body: io.NopCloser(strings.NewReader("zip-bytes")),
		}, nil
	})
	p, _ := proxyFor(t, func(c *vm.EgressConfig) {
		c.GoProxy = "https://proxy.example"
		c.Transport = rt
	})

	rec := do(t, p, http.MethodGet,
		"/goproxy/mod.zip?to=https://storage.googleapis.com/blob", "", nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "zip-bytes", rec.Body.String())
	assert.Empty(t, rec.Header().Get("Set-Cookie"))

	for _, to := range []string{
		"https://evil.example/blob", "http://storage.googleapis.com/blob",
	} {
		rec = do(t, p, http.MethodGet, "/goproxy/mod.zip?to="+to, "", nil)
		assert.Equal(t, http.StatusFound, rec.Code, to)
	}
	assert.Equal(t, []string{"storage.googleapis.com"}, fetched)
}

func TestAProviderRouteAddsItsKeyAsABearerOrItsOwnHeader(t *testing.T) {
	p, up := proxyFor(t, func(cfg *vm.EgressConfig) {
		cfg.Providers = []vm.ProviderRoute{
			{
				Name: "local", Kind: vm.ProviderOpenAICompatible, URL: cfg.Server + "/v1",
				Key: func() (string, error) { return "real-local", nil }, KeyHeader: "",
			},
			{
				Name: "g", Kind: vm.ProviderOpenAICompatible, URL: cfg.Server,
				Key:       func() (string, error) { return "real-g", nil },
				KeyHeader: vm.GeminiKeyHeader,
			},
			{Name: "claude", Kind: vm.ProviderAnthropic, URL: cfg.Server, Key: nil,
				KeyHeader: ""},
		}
	})

	rec := do(t, p, http.MethodPost, "/provider-local/chat", "{}",
		map[string]string{"Authorization": "Bearer placeholder"})
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/v1/chat", up.got.URL.Path)
	assert.Equal(t, "Bearer real-local", up.got.Header.Get("Authorization"))

	do(t, p, http.MethodPost, "/provider-g/x", "{}", nil)
	assert.Equal(t, "real-g", up.got.Header.Get(vm.GeminiKeyHeader))

	do(t, p, http.MethodPost, "/provider-claude/v1/messages", "{}",
		map[string]string{"Authorization": "Bearer vm-token"})
	assert.Equal(t, "Bearer vm-token", up.got.Header.Get("Authorization"))

	assert.Equal(t, http.StatusForbidden,
		do(t, p, http.MethodPost, "/provider-other/x", "{}", nil).Code)
}

func TestABadProviderRouteIsRefused(t *testing.T) {
	for name, prov := range map[string]vm.ProviderRoute{
		"name": {
			Name: "A b", Kind: vm.ProviderAnthropic, URL: "https://x.example",
			Key: nil, KeyHeader: "",
		},
		"no key": {
			Name: "a", Kind: vm.ProviderOpenAICompatible, URL: "https://x.example",
			Key: nil, KeyHeader: "",
		},
		"url": {
			Name: "a", Kind: vm.ProviderAnthropic, URL: "nope", Key: nil, KeyHeader: "",
		},
	} {
		_, err := vm.NewEgressProxy(vm.EgressConfig{
			Audit:  nil,
			Server: "", MCPToken: nil, Providers: []vm.ProviderRoute{prov}, MCPServers: nil,
			Credentials: nil, MCPRejected: nil, Transport: nil, GoProxy: "", NPM: "",
			RubyGems: "",
			NixCache: "", NixSrc: "", GoVuln: "", FetchHosts: nil, Dial: nil, Log: nil,
		})
		assert.Error(t, err, name)
	}
}

func TestAGoModulePathWithAnEscapedBangIsServed(t *testing.T) {
	p, up := proxyFor(t, func(c *vm.EgressConfig) {
		c.GoProxy = c.Providers[0].URL + "/gomod"
	})

	rec := do(t, p, http.MethodGet,
		"/goproxy/github.com/%21make%21now%21just/heredoc/@v/v1.0.0.zip", "", nil)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/gomod/github.com/!make!now!just/heredoc/@v/v1.0.0.zip",
		up.got.URL.Path)

	rec = do(t, p, http.MethodGet, "/goproxy/github.com/%41/x/@v/list", "", nil)
	assert.Equal(t, http.StatusBadRequest, rec.Code, "other escapes stay refused")
}

func TestAGoModulePathWithAPlainBangIsServed(t *testing.T) {
	p, up := proxyFor(t, func(c *vm.EgressConfig) {
		c.GoProxy = c.Providers[0].URL + "/gomod"
	})
	req := httptest.NewRequest(http.MethodGet,
		"/goproxy/github.com/!make!now!just/heredoc/@v/v1.0.0.info", nil)
	// What the proxy sees from a sandbox: a RawPath with nothing escaped.
	req.URL.RawPath = req.URL.Path
	rec := httptest.NewRecorder()

	p.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/gomod/github.com/!make!now!just/heredoc/@v/v1.0.0.info",
		up.got.URL.Path)
}
