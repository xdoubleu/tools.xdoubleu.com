package vm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// EgressProxyPort is where the proxy listens on a job network's gateway.
	EgressProxyPort = 8118

	// AnthropicURL and OpenRouterURL are the upstreams of the providers a factory job
	// uses by default.
	AnthropicURL  = "https://api.anthropic.com"
	OpenRouterURL = "https://openrouter.ai/api"

	goProxyURL  = "https://proxy.golang.org"
	npmURL      = "https://registry.npmjs.org"
	rubyGemsURL = "https://rubygems.org"
	nixCacheURL = "https://cache.nixos.org"
	nixSrcURL   = "https://codeload.github.com"
	goVulnURL   = "https://vuln.go.dev"

	maxProxyBody      = 64 << 20
	proxyHeaderWait   = 15 * time.Second
	upstreamHeaderMax = 10 * time.Minute
	proxyStopWait     = 5 * time.Second
	tunnelHalves      = 2
)

// EgressConfig says where the proxy sends traffic and which credentials it adds.
type EgressConfig struct {
	// Server is the API root, like Config.Server; the board's MCP endpoint is
	// <Server>/apps/mcp.
	Server string
	// MCPToken returns the credential to add. A nil one leaves the route out: the VM
	// then cannot reach the board at all.
	MCPToken func(ctx context.Context) (string, error)
	// Providers are the model providers, each reached at /provider-<name>/.
	Providers []ProviderRoute
	// MCPServers are further MCP servers, each reached at /mcp-<name>.
	MCPServers []MCPServer
	// Credentials are APIs reached at /cred-<name>/ with a host session added.
	Credentials []CredentialRoute
	// MCPRejected, when set, is called when the board answers 401, so a token it
	// revoked early is not served again.
	MCPRejected func()
	// Transport is how the upstream is reached; nil means a TLS default.
	Transport http.RoundTripper
	GoProxy   string
	NPM       string
	RubyGems  string
	// NixCache and NixSrc are the Nix binary cache and the GitHub tarball host a
	// flake's inputs come from.
	NixCache string
	NixSrc   string
	// GoVuln is the Go vulnerability database, for govulncheck.
	GoVuln string
	// FetchHosts are the "host:port" a CONNECT tunnel may reach, for Nix's
	// fixed-output source fetches; nil means the defaults, empty none.
	FetchHosts []string
	// Dial opens a tunnel's upstream connection; nil means a plain TCP dial.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// Audit adds the prod-pentest routine's routes; nil, for every other job, none.
	Audit *AuditRoutes
	Log   *slog.Logger
}

// MCPServer is an MCP server the VM reaches through the proxy at /mcp-<Name>, with
// no credential of its own: the proxy adds the bearer token.
type MCPServer struct {
	// Name is lower-case letters, digits and dashes, and is not "tools-apps", the board's.
	Name string
	// URL is the server's fixed endpoint.
	URL string
	// Token returns the access token to add.
	Token func(ctx context.Context) (string, error)
	// Rejected, when set, is called when the server answers 401, so the next request
	// gets a fresh token.
	Rejected func()
}

// MCPServerName reports whether name can name an MCP server.
func MCPServerName(name string) bool {
	return mcpName.MatchString(name) && name != "tools-apps"
}

var mcpName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

// route is one fixed destination. Nothing the VM sends can name another.
type route struct {
	name   string
	prefix string
	// exact, when set, matches only the prefix itself.
	exact  bool
	target *url.URL
	// auth, when set, replaces the request's Authorization with its result;
	// otherwise the request's own passes through.
	auth func(ctx context.Context) (string, error)
	// header names the header auth fills; empty means Authorization.
	header string
	// rejected, when set, hears of a 401 from the upstream.
	rejected func()
	// readOnly refuses everything but GET and HEAD.
	readOnly bool
	// followHosts lists the hosts a redirect from the upstream may be followed to,
	// here at the proxy, since the VM can't reach them.
	followHosts []string
	// rules marks a credential route: only requests allow permits (and deny does
	// not refuse) pass, and PUT and PATCH are accepted.
	rules       bool
	allow, deny []string
	// pace, when set, serialises the route's requests and spaces them out.
	pace *pace
}

// EgressProxy is the only way out of a job's VM (docs/engineering/factory.md): a handful of fixed
// routes to the model providers and the board, with the real credentials added here
// where the VM can't read them. It is not a general proxy: no URL comes from the VM.
type EgressProxy struct {
	routes []route
	rp     *httputil.ReverseProxy
	rt     http.RoundTripper
	log    *slog.Logger
	// fetchHosts and dial serve CONNECT.
	fetchHosts []string
	dial       func(ctx context.Context, network, addr string) (net.Conn, error)
	// board is the board's endpoint and token source, for a sandbox that reaches the
	// board through a gateway provider instead of /mcp.
	board *BoardAccess
	// mcp are the further MCP servers' routes, for the same.
	mcp []MCPServer
}

// BoardAccess is how the job reaches the board's MCP server.
type BoardAccess struct {
	// URL is the MCP endpoint.
	URL string
	// Token returns the job's current access token.
	Token func(ctx context.Context) (string, error)
}

// Board returns the board's access, nil when the job has none.
func (p *EgressProxy) Board() *BoardAccess { return p.board }

// MCPServers returns the further MCP servers the job's proxy routes.
func (p *EgressProxy) MCPServers() []MCPServer { return p.mcp }

// defaultFetchHosts is where Nix's fixed-output fetches (fetchFromGitHub and
// the tarballs.nixos.org bootstrap sources) come from.
func defaultFetchHosts() []string {
	return []string{"github.com:443", "codeload.github.com:443", "tarballs.nixos.org:443"}
}

type authKey struct{}

// Provider kinds.
const (
	ProviderOpenAICompatible = "openai-compatible"
	ProviderAnthropic        = "anthropic"
)

// ProviderRoute is a model provider the VM reaches at /provider-<Name>/.
type ProviderRoute struct {
	Name string
	// Kind is a Provider* constant. An anthropic provider passes the VM's own token
	// through; the others get Key.
	Kind string
	URL  string
	// Key returns the stored key; nil leaves the route without one.
	Key func() (string, error)
	// KeyHeader names the header Key fills; empty means a bearer Authorization.
	KeyHeader string
}

// bearer turns a stored key into a route's Authorization.
func bearer(key func() (string, error)) func(context.Context) (string, error) {
	return func(context.Context) (string, error) {
		k, err := key()
		return "Bearer " + k, err
	}
}

// NewEgressProxy builds the proxy for one job.
func NewEgressProxy(cfg EgressConfig) (*EgressProxy, error) {
	p := &EgressProxy{
		routes: nil, rp: nil, rt: nil, log: cfg.Log,
		fetchHosts: orHosts(cfg.FetchHosts), dial: orDial(cfg.Dial), board: nil, mcp: nil,
	}
	if p.log == nil {
		p.log = slog.New(slog.DiscardHandler)
	}
	if err := p.addProviders(cfg.Providers); err != nil {
		return nil, err
	}
	if err := p.addMCPServers(cfg.MCPServers); err != nil {
		return nil, err
	}
	if err := p.addCredentials(cfg.Credentials); err != nil {
		return nil, err
	}
	if err := p.addAudit(cfg.Audit); err != nil {
		return nil, err
	}
	if cfg.MCPToken != nil && cfg.Server != "" {
		token := cfg.MCPToken
		endpoint := strings.TrimRight(cfg.Server, "/") + "/apps/mcp"
		p.board = &BoardAccess{URL: endpoint, Token: token}
		err := p.addRoute("mcp", "/mcp", true, endpoint,
			func(ctx context.Context) (string, error) {
				t, err := token(ctx)
				return "Bearer " + t, err
			}, cfg.MCPRejected)
		if err != nil {
			return nil, err
		}
	}
	// Dependency registries: public, unauthenticated, read-only.
	// The Go proxy answers a module zip with a redirect to its blob store.
	for _, reg := range []struct {
		name, prefix, base string
		follow             []string
	}{
		{"goproxy", "/goproxy/", orDefault(cfg.GoProxy, goProxyURL),
			[]string{"storage.googleapis.com"}},
		{"npm", "/npm/", orDefault(cfg.NPM, npmURL), nil},
		{"rubygems", "/rubygems/", orDefault(cfg.RubyGems, rubyGemsURL), nil},
		{"nixcache", "/nixcache/", orDefault(cfg.NixCache, nixCacheURL), nil},
		{"nixsrc", "/nixsrc/", orDefault(cfg.NixSrc, nixSrcURL), nil},
		{"govuln", "/govuln/", orDefault(cfg.GoVuln, goVulnURL), nil},
	} {
		if err := p.addRoute(reg.name, reg.prefix, false, reg.base, nil, nil); err != nil {
			return nil, err
		}
		p.routes[len(p.routes)-1].readOnly = true
		p.routes[len(p.routes)-1].followHosts = reg.follow
	}
	transport := cfg.Transport
	if transport == nil {
		base, ok := http.DefaultTransport.(*http.Transport)
		if !ok {
			return nil, errors.New("no default transport")
		}
		t := base.Clone()
		// The destinations are fixed; the host's HTTPS_PROXY must not reroute the
		// credentials that are added here.
		t.Proxy = nil
		t.ResponseHeaderTimeout = upstreamHeaderMax
		transport = t
	}
	p.rt = transport
	p.rp = &httputil.ReverseProxy{ //nolint:exhaustruct // defaults for the rest
		Rewrite:        p.rewrite,
		Transport:      transport,
		FlushInterval:  -1, // stream events as they come
		ModifyResponse: p.modifyResponse,
		ErrorHandler:   p.upstreamError,
	}
	return p, nil
}

// addRoute adds a fixed route to base.
func (p *EgressProxy) addRoute(
	name, prefix string, exact bool, base string,
	auth func(context.Context) (string, error), rejected func(),
) error {
	target, err := url.Parse(base)
	if err != nil || target.Scheme == "" || target.Host == "" {
		return fmt.Errorf("egress route %s: bad upstream %q", name, base)
	}
	p.routes = append(p.routes, route{
		name: name, prefix: prefix, exact: exact, target: target, auth: auth,
		rejected: rejected, readOnly: false, header: "", followHosts: nil,
		rules: false, allow: nil, deny: nil, pace: nil,
	})
	return nil
}

// addProviders adds each provider's route, /provider-<name>/.
func (p *EgressProxy) addProviders(providers []ProviderRoute) error {
	for _, prov := range providers {
		if !MCPServerName(prov.Name) {
			return fmt.Errorf("egress route: bad provider %q", prov.Name)
		}
		var auth func(context.Context) (string, error)
		switch {
		case prov.Kind == ProviderAnthropic:
		case prov.Key == nil:
			return fmt.Errorf("egress route: provider %q has no key", prov.Name)
		case prov.KeyHeader != "":
			key := prov.Key
			auth = func(context.Context) (string, error) { return key() }
		default:
			auth = bearer(prov.Key)
		}
		name := "provider-" + prov.Name
		if err := p.addRoute(name, "/"+name+"/", false, prov.URL, auth, nil); err != nil {
			return err
		}
		if auth != nil {
			p.routes[len(p.routes)-1].header = prov.KeyHeader
		}
	}
	return nil
}

// addMCPServers adds each server's route, /mcp-<name>.
func (p *EgressProxy) addMCPServers(servers []MCPServer) error {
	p.mcp = servers
	for _, srv := range servers {
		if !MCPServerName(srv.Name) || srv.Token == nil {
			return fmt.Errorf("egress route: bad MCP server %q", srv.Name)
		}
		err := p.addRoute("mcp-"+srv.Name, "/mcp-"+srv.Name, true, srv.URL,
			func(ctx context.Context) (string, error) {
				t, err := srv.Token(ctx)
				return "Bearer " + t, err
			}, srv.Rejected)
		if err != nil {
			return err
		}
	}
	return nil
}

// match finds the route for a request path and the path under it.
func (p *EgressProxy) match(requestPath string) (*route, string) {
	for i := range p.routes {
		r := &p.routes[i]
		switch {
		case r.exact && requestPath == r.prefix:
			return r, ""
		case !r.exact && strings.HasPrefix(requestPath, r.prefix):
			return r, strings.TrimPrefix(requestPath, strings.TrimSuffix(r.prefix, "/"))
		}
	}
	return nil, ""
}

// rawRest is the encoded path under the route; only the npm registry takes an
// encoded slash, as scoped packages are @scope%2fname.
func (p *EgressProxy) rawRest(rt *route, rawPath string) (string, bool) {
	if rawPath == "" || rt == nil {
		return "", true
	}
	if rt.name != "npm" {
		return "", false
	}
	_, rest := p.match(rawPath)
	return rest, true
}

// ServeHTTP implements http.Handler.
func (p *EgressProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		p.tunnel(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodPost, http.MethodDelete, http.MethodHead,
		http.MethodPut, http.MethodPatch:
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	canonicalBang(r.URL)
	// A route's base is a prefix, so a path that climbs out of it, or that is encoded
	// in a way other than the canonical one, is refused rather than cleaned.
	if (r.URL.RawPath != "" && !onlyEncodedSlashes(r.URL.RawPath)) ||
		hasDotSegment(r.URL.Path) {
		p.log.Warn("egress bad path", "path", safePath(r.URL.EscapedPath()),
			"raw", safePath(r.RequestURI), "rawpath", safePath(r.URL.RawPath))
		http.Error(w, "bad path", http.StatusBadRequest)
		return
	}
	rt, rest := p.match(r.URL.Path)
	rawRest, ok := p.rawRest(rt, r.URL.RawPath)
	if !ok {
		p.log.Warn("egress bad path", "path", safePath(r.URL.EscapedPath()),
			"raw", safePath(r.RequestURI), "rawpath", safePath(r.URL.RawPath))
		http.Error(w, "bad path", http.StatusBadRequest)
		return
	}
	if rt == nil {
		p.log.Warn("egress refused", "method", r.Method, "path", safePath(r.URL.Path))
		http.Error(w, "not allowed", http.StatusForbidden)
		return
	}
	if rt.rules {
		if !rt.permits(r.Method, rest) {
			p.log.Warn("egress denied", "route", rt.name, "method", r.Method,
				"path", safePath(rest))
			http.Error(w, "denied by credential rules", http.StatusForbidden)
			return
		}
	} else if r.Method == http.MethodPut || r.Method == http.MethodPatch {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if rt.readOnly && r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	release, ok := p.auditGate(w, r, rt, rest)
	if !ok {
		return
	}
	defer release()
	ctx := r.Context()
	if rt.auth != nil {
		header, err := rt.auth(ctx)
		if err != nil || header == "" || header == "Bearer " {
			// The error never carries a response body or a secret, so it is safe to log.
			p.log.Error("egress credential unavailable", "route", rt.name, "err", err)
			http.Error(w, "credential unavailable", http.StatusBadGateway)
			return
		}
		ctx = context.WithValue(ctx, authKey{}, header)
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxProxyBody)
	r2 := r.WithContext(context.WithValue(ctx, routeKey{}, routed{
		route: rt, rest: rest, rawRest: rawRest,
	}))
	p.rp.ServeHTTP(w, r2)
}

func orHosts(hosts []string) []string {
	if hosts == nil {
		return defaultFetchHosts()
	}
	return hosts
}

func orDial(
	dial func(context.Context, string, string) (net.Conn, error),
) func(context.Context, string, string) (net.Conn, error) {
	if dial == nil {
		var d net.Dialer
		d.Timeout = proxyHeaderWait
		return d.DialContext
	}
	return dial
}

// tunnel serves CONNECT to a fetch host, so a Nix build's fixed-output fetch
// (hash-checked, no credentials) reaches its source; any other host is refused.
func (p *EgressProxy) tunnel(w http.ResponseWriter, r *http.Request) {
	if !slices.Contains(p.fetchHosts, r.Host) {
		p.log.Warn("egress tunnel refused", "host", safePath(r.Host))
		http.Error(w, "not allowed", http.StatusForbidden)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "tunnel unsupported", http.StatusInternalServerError)
		return
	}
	up, err := p.dial(r.Context(), "tcp", r.Host)
	if err != nil {
		p.log.Warn("egress tunnel failed", "host", safePath(r.Host))
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
		return
	}
	conn, buf, err := hj.Hijack()
	if err != nil {
		_ = up.Close()
		return
	}
	p.log.Info("egress", "route", "fetch", "method", r.Method)
	_, _ = buf.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
	if buf.Flush() != nil {
		_ = conn.Close()
		_ = up.Close()
		return
	}
	done := make(chan struct{}, tunnelHalves)
	pipe := func(dst, src net.Conn, from io.Reader) {
		_, _ = io.Copy(dst, from)
		_ = dst.Close()
		_ = src.Close()
		done <- struct{}{}
	}
	go pipe(up, conn, buf)
	go pipe(conn, up, up)
	<-done
	<-done
}

type routeKey struct{}

type routed struct {
	route *route
	rest  string
	// rawRest is rest as the VM encoded it, set only when it holds an encoded slash.
	rawRest string
}

// rewrite points the outgoing request at the route's fixed upstream.
func (p *EgressProxy) rewrite(pr *httputil.ProxyRequest) {
	got, _ := pr.In.Context().Value(routeKey{}).(routed)
	rt := got.route
	out := pr.Out
	out.URL.Scheme = rt.target.Scheme
	out.URL.Host = rt.target.Host
	out.Host = rt.target.Host
	// Joined as sent, not cleaned: a trailing slash or a double one is the VM's own.
	out.URL.Path = strings.TrimSuffix(rt.target.Path, "/") + got.rest
	out.URL.RawPath = ""
	if got.rawRest != "" {
		out.URL.RawPath = strings.TrimSuffix(rt.target.Path, "/") + got.rawRest
	}
	for _, h := range []string{
		"Cookie", "Proxy-Authorization", "Proxy-Connection", "Forwarded", "Via",
	} {
		out.Header.Del(h)
	}
	if header, ok := pr.In.Context().Value(authKey{}).(string); ok {
		out.Header.Del("X-Api-Key")
		if rt.header != "" {
			out.Header.Del("Authorization")
			out.Header.Set(rt.header, header)
		} else {
			out.Header.Set("Authorization", header)
		}
	}
	p.log.Info("egress", "route", rt.name, "method", out.Method)
}

// modifyResponse keeps an upstream from planting state in the VM, and tells a route
// whose credential was refused.
func (p *EgressProxy) modifyResponse(resp *http.Response) error {
	resp.Header.Del("Set-Cookie")
	got, ok := resp.Request.Context().Value(routeKey{}).(routed)
	if !ok {
		return nil
	}
	if resp.StatusCode == http.StatusUnauthorized && got.route.rejected != nil {
		got.route.rejected()
	}
	return p.followRedirect(resp, got.route)
}

// followsHost reports whether host is in hosts; "*.x" matches any subdomain of x.
func followsHost(hosts []string, host string) bool {
	for _, h := range hosts {
		if suffix, ok := strings.CutPrefix(h, "*"); ok {
			if strings.HasSuffix(host, suffix) && len(host) > len(suffix) {
				return true
			}
		} else if h == host {
			return true
		}
	}
	return false
}

// followRedirect replaces a redirect to one of the route's followHosts with the
// target's own response. Any other redirect passes through to the VM.
func (p *EgressProxy) followRedirect(resp *http.Response, rt *route) error {
	switch resp.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	default:
		return nil
	}
	loc, err := resp.Location()
	if err != nil || loc.Scheme != "https" ||
		!followsHost(rt.followHosts, loc.Hostname()) {
		return nil //nolint:nilerr // an unfollowable redirect passes through
	}
	ctx := resp.Request.Context()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loc.String(), nil)
	if err != nil {
		return nil //nolint:nilerr // an unfollowable redirect passes through
	}
	next, err := p.rt.RoundTrip(req) //nolint:bodyclose // handed on as resp's body
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	next.Header.Del("Set-Cookie")
	next.Request = resp.Request
	*resp = *next
	return nil
}

// upstreamError answers for a failed upstream without echoing its error, which
// could carry a header.
func (p *EgressProxy) upstreamError(w http.ResponseWriter, r *http.Request, err error) {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return
	}
	p.log.Warn("egress upstream failed", "path", safePath(r.URL.Path))
	http.Error(w, "upstream unavailable", http.StatusBadGateway)
}

// canonicalBang drops a RawPath that differs from the canonical encoding only in
// "!", which Go's module paths use for an upper-case letter: a client sends it
// plain or as %21, and Go's URL parser keeps either as a non-canonical RawPath.
func canonicalBang(u *url.URL) {
	if u.RawPath == "" {
		return
	}
	plain := &url.URL{Path: u.Path}
	if plain.EscapedPath() == strings.ReplaceAll(u.RawPath, "%21", "!") ||
		!strings.Contains(u.RawPath, "%") {
		u.RawPath = ""
	}
}

// onlyEncodedSlashes reports an escaped path whose sole percent-escapes are %2f.
func onlyEncodedSlashes(raw string) bool {
	return !strings.Contains(
		strings.NewReplacer("%2f", "", "%2F", "").Replace(raw), "%")
}

// hasDotSegment reports a "." or ".." path segment.
func hasDotSegment(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

// safePath is a request path fit for a log line.
func safePath(p string) string {
	const maxLogPath = 80
	p = strings.NewReplacer("\n", "", "\r", "").Replace(p)
	if len(p) > maxLogPath {
		return p[:maxLogPath]
	}
	return p
}

// Listen serves the proxy on the job network's gateway address, and only there: a
// wildcard address would also be reachable from the VM through the host's other
// services. The returned func stops it and the string is the bound address. It is
// ContainerSandbox's Proxy.
func (p *EgressProxy) Listen(gateway string, port int) (func(), string, error) {
	addr, err := netip.ParseAddr(gateway)
	if err != nil || addr.IsUnspecified() || addr.IsLoopback() || addr.IsMulticast() {
		return nil, "", fmt.Errorf("refusing to listen on %q", gateway)
	}
	return p.listen(gateway, port)
}

// ListenLoopback serves the proxy on a free port of 127.0.0.1, for a harness that
// runs on the host (wardcase exec) and so reaches it without a VM network. Every
// local user can reach it: it is for the owner's own machine.
func (p *EgressProxy) ListenLoopback() (func(), string, error) {
	return p.listen("127.0.0.1", 0)
}

func (p *EgressProxy) listen(host string, port int) (func(), string, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp",
		net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, "", fmt.Errorf("egress proxy: %w", err)
	}
	srv := &http.Server{
		Handler:           p,
		ReadHeaderTimeout: proxyHeaderWait,
	}
	go func() { _ = srv.Serve(ln) }()
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), proxyStopWait)
		defer cancel()
		if srv.Shutdown(ctx) != nil {
			_ = srv.Close()
		}
	}, ln.Addr().String(), nil
}
