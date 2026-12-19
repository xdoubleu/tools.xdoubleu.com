package ward

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"tools.xdoubleu.com/wardcase/vm"
)

// MCP servers are device configuration (config.toml's [[mcp]]) and signed in on the
// host (mcp_oauth.go). The keychain keeps the registration and refresh token; the
// egress proxy adds the access token, so no token enters the VM (docs/engineering/wardcase.md).

// mcpAccount is the keychain account of a server's sign-in.
func mcpAccount(name string) string { return "mcp-" + name }

// SaveMCP keeps a server's sign-in in the keychain.
func SaveMCP(store Secrets, name string, creds MCPCreds) error {
	data, err := json.Marshal(creds) //nolint:gosec // for the keychain
	if err != nil {
		return fmt.Errorf("mcp %s: %w", name, err)
	}
	return store.Set(mcpAccount(name), string(data))
}

// LoginMCP signs the named configured server in and keeps the result.
func LoginMCP(
	ctx context.Context, cfg Config, store Secrets, l MCPLogin, name string,
) error {
	server, ok := cfg.MCPServer(name)
	if !ok {
		return fmt.Errorf("no [[mcp]] named %q in the config", name)
	}
	return signInServer(ctx, store, l, server)
}

func signInServer(
	ctx context.Context, store Secrets, l MCPLogin, server MCPConfig,
) error {
	creds, err := l.Login(ctx, server)
	if err != nil {
		return err
	}
	return SaveMCP(store, server.Name, creds)
}

// LogoutMCP removes a server's stored sign-in.
func LogoutMCP(store Secrets, name string) error {
	return store.Delete(mcpAccount(name))
}

func loadMCP(store Secrets, name string) (MCPCreds, bool, error) {
	var none MCPCreds
	raw, err := store.Get(mcpAccount(name))
	if errors.Is(err, ErrNoSecret) {
		return none, false, nil
	}
	if err != nil {
		return none, false, err
	}
	var creds MCPCreds
	if err = json.Unmarshal([]byte(raw), &creds); err != nil || creds.RefreshToken == "" {
		return none, false, nil //nolint:nilerr // unreadable means not signed in
	}
	return creds, true, nil
}

// MCPSignedIn reports whether the named server has a stored sign-in.
func MCPSignedIn(store Secrets, name string) (bool, error) {
	_, ok, err := loadMCP(store, name)
	return ok, err
}

// mcpToken hands out a server's access token, refreshing it when it expires or the
// server rejected it, and keeping a rotated refresh token.
type mcpToken struct {
	hc    *http.Client
	name  string
	store Secrets

	mu    sync.Mutex
	creds MCPCreds
	tok   *oauth2.Token
}

// Token returns the current access token.
func (m *mcpToken) Token(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tok.Valid() {
		return m.tok.AccessToken, nil
	}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, m.hc)
	src := m.creds.config().TokenSource(ctx, &oauth2.Token{
		AccessToken: "", TokenType: "", RefreshToken: m.creds.RefreshToken,
		Expiry: time.Time{}, ExpiresIn: 0,
	})
	tok, err := src.Token()
	if err != nil {
		return "", fmt.Errorf("refresh the %s sign-in (wardcase mcp login %s): %w",
			m.name, m.name, err)
	}
	if tok.RefreshToken != "" && tok.RefreshToken != m.creds.RefreshToken {
		m.creds.RefreshToken = tok.RefreshToken
		if err = SaveMCP(m.store, m.name, m.creds); err != nil {
			return "", err
		}
	}
	m.tok = tok
	return tok.AccessToken, nil
}

// Reject drops the access token the server refused, so the next request refreshes.
func (m *mcpToken) Reject() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tok = nil
}

// signInGone says err is the authorization server refusing the stored sign-in for
// good (a revoked or expired refresh token), not a network failure.
func signInGone(err error) bool {
	var re *oauth2.RetrieveError
	if !errors.As(err, &re) {
		return false
	}
	switch re.ErrorCode {
	case "invalid_grant", "invalid_client", "unauthorized_client":
		return true
	}
	return re.Response != nil && re.Response.StatusCode == http.StatusUnauthorized
}

// mcpRoute is the proxy route for a server if it is signed in. A stored sign-in the
// authorization server refuses is dropped, so the server counts as not signed in; a
// network failure keeps the route, and the proxy retries on use.
func mcpRoute(
	ctx context.Context, hc *http.Client, store Secrets, server MCPConfig,
) (vm.MCPServer, bool, error) {
	var none vm.MCPServer
	creds, ok, err := loadMCP(store, server.Name)
	if err != nil {
		return none, false, fmt.Errorf("mcp %s: %w", server.Name, err)
	}
	if !ok {
		return none, false, nil
	}
	tok := &mcpToken{
		hc: hc, name: server.Name, store: store, creds: creds,
		mu: sync.Mutex{}, tok: nil,
	}
	if _, err = tok.Token(ctx); err != nil && signInGone(err) {
		return none, false, LogoutMCP(store, server.Name)
	}
	return vm.MCPServer{
		Name: server.Name, URL: server.URL, Token: tok.Token, Rejected: tok.Reject,
	}, true, nil
}

// MCPServers is the proxy routes for the given servers that are signed in, and the
// names of the ones that are not, or whose sign-in the server no longer accepts.
// Headless runs get only servers with jobs set.
func MCPServers(
	ctx context.Context, configured []MCPConfig, store Secrets, headless bool,
) ([]vm.MCPServer, []string, error) {
	var servers []vm.MCPServer
	var missing []string
	hc := &http.Client{Timeout: oauthTimeout}
	for _, server := range configured {
		if headless && !server.Jobs {
			continue
		}
		route, ok, err := mcpRoute(ctx, hc, store, server)
		if err != nil {
			return nil, nil, err
		}
		if ok {
			servers = append(servers, route)
		} else {
			missing = append(missing, server.Name)
		}
	}
	return servers, missing, nil
}

// MCPNeedingSignIn names the servers (jobs-marked ones only, if headless) with no
// stored sign-in. It reads the keychain only, so a sign-in the server has since
// revoked shows once a run finds it out.
func MCPNeedingSignIn(
	configured []MCPConfig, store Secrets, headless bool,
) ([]string, error) {
	var names []string
	for _, server := range configured {
		if headless && !server.Jobs {
			continue
		}
		ok, err := MCPSignedIn(store, server.Name)
		if err != nil {
			return nil, fmt.Errorf("mcp %s: %w", server.Name, err)
		}
		if !ok {
			names = append(names, server.Name)
		}
	}
	return names, nil
}

// signIn runs the sign-in flow for each server in turn, in the browser, before the
// VM starts. A server whose sign-in fails or is cancelled is skipped for the session
// with a note and not asked again; only the user's own interrupt stops the run.
func (r *Runner) signIn(
	ctx context.Context, store Secrets, servers []MCPConfig,
) ([]vm.MCPServer, []string, error) {
	var got []vm.MCPServer
	var skipped []string
	hc := &http.Client{Timeout: oauthTimeout}
	for _, server := range servers {
		if r.declined[server.Name] {
			skipped = append(skipped, server.Name)
			continue
		}
		fmt.Fprintf(r.Notes, "wardcase: MCP server %s needs a sign-in\n", server.Name)
		err := signInServer(ctx, store, *r.MCPLogin, server)
		if err == nil {
			var route vm.MCPServer
			var ok bool
			if route, ok, err = mcpRoute(ctx, hc, store, server); ok {
				got = append(got, route)
				continue
			}
			if err == nil {
				err = errors.New("the server did not accept the new sign-in")
			}
		}
		if ctx.Err() != nil {
			return nil, nil, fmt.Errorf("sign in to %s: %w", server.Name, ctx.Err())
		}
		if r.declined == nil {
			r.declined = map[string]bool{}
		}
		r.declined[server.Name] = true
		skipped = append(skipped, server.Name)
		fmt.Fprintf(r.Notes, "wardcase: skipping MCP server %s for this session: %v\n",
			server.Name, err)
	}
	return got, skipped, nil
}

// addMCP puts the configured, signed-in servers on the proxy and tells the VM their
// names; the ones not signed in are named on Notes. Credentials follow, narrowed alike.
func (r *Runner) addMCP(
	ctx context.Context, egress *vm.EgressConfig, env map[string]string,
	headless bool, checkout string,
) error {
	repo, err := LoadRepoConfig(checkout)
	if err != nil {
		return err
	}
	allowed, unknown := repo.narrow(r.Config.MCP)
	for _, name := range unknown {
		fmt.Fprintf(r.Notes, "wardcase: the repo lists MCP server %s, which the device "+
			"does not configure\n", name)
	}
	servers, missing, err := MCPServers(ctx, allowed, r.Secrets, headless)
	if err != nil {
		return err
	}
	if !headless && r.MCPLogin != nil && len(missing) > 0 {
		var signedIn []vm.MCPServer
		pending := make([]MCPConfig, 0, len(missing))
		for _, s := range allowed {
			if slices.Contains(missing, s.Name) {
				pending = append(pending, s)
			}
		}
		if signedIn, missing, err = r.signIn(ctx, r.Secrets, pending); err != nil {
			return err
		}
		servers = append(servers, signedIn...)
	}
	egress.MCPServers = servers
	names := make([]string, 0, len(servers))
	for _, s := range servers {
		names = append(names, s.Name)
	}
	slices.Sort(names)
	if len(names) > 0 {
		env[vm.MCPServersEnv] = strings.Join(names, " ")
	}
	for _, name := range missing {
		fmt.Fprintf(r.Notes,
			"wardcase: MCP server %s is not signed in (wardcase mcp login %s)\n", name, name)
	}
	r.addCredentials(ctx, egress, env, headless, repo)
	return nil
}
