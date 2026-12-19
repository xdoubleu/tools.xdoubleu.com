package vm

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"tools.xdoubleu.com/wardcase/internal/openshell"
	pb "tools.xdoubleu.com/wardcase/internal/openshell/gen/openshellv1"
	"tools.xdoubleu.com/wardcase/internal/openshell/gen/sandboxv1"
)

// What a job's secrets become in the sandbox (docs/engineering/factory.md): the gateway keeps
// the credential in a per-job provider and writes it into the request, so the
// sandbox holds a placeholder.
const (
	// ClaudeTokenEnv is Claude Code's token, which the `claude-code` provider
	// profile holds and whose placeholder the sandbox gets.
	ClaudeTokenEnv = "CLAUDE_CODE_OAUTH_TOKEN" //nolint:gosec // a variable name
	// APIDirectEnv tells the Claude Code prelude to call Anthropic itself, not
	// through the proxy's /provider-<name> route.
	APIDirectEnv = "WARDCASE_API_DIRECT"
	// BoardURLEnv is the board's MCP endpoint the Claude Code prelude calls
	// directly, with BoardTokenEnv's placeholder as its bearer.
	BoardURLEnv   = "WARDCASE_BOARD_URL"
	BoardTokenEnv = "WARDCASE_BOARD_TOKEN"
	// MCPURLEnvPrefix and MCPTokenEnvPrefix start the variables of a public MCP
	// server reached directly, each followed by its name upper-cased with dashes as
	// underscores.
	MCPURLEnvPrefix   = "WARDCASE_MCP_URL_"
	MCPTokenEnvPrefix = "WARDCASE_MCP_TOKEN_" //nolint:gosec // a variable name

	claudeProfile = "claude-code"
	boardPrefix   = "wardcase-board-"
	mcpPrefix     = "wardcase-mcp-"
)

// boardRefresh is how often a job's board token is looked at; the source returns
// the cached one until it nears its end.
//
//nolint:gochecknoglobals // a tunable tests shorten
var boardRefresh = time.Minute

// boardSource is a job proxy that knows where the board is and how to sign in to it.
type boardSource interface{ Board() *BoardAccess }

// mcpSource is a job proxy that routes further MCP servers.
type mcpSource interface{ MCPServers() []MCPServer }

var (
	_ boardSource = (*EgressProxy)(nil)
	_ mcpSource   = (*EgressProxy)(nil)
)

// jobSecrets are one sandbox's providers, which die with it.
type jobSecrets struct {
	client *openshell.Client
	names  []string
	stop   context.CancelFunc
	wg     sync.WaitGroup
}

// attachSecrets is the spec with each secret it holds moved into a provider: the names
// to attach to the sandbox and the environment the placeholders replace.
func (s *OpenShellSandbox) attachSecrets(
	ctx context.Context,
	sandbox string,
	spec SandboxSpec,
) (SandboxSpec, *jobSecrets, error) {
	js := &jobSecrets{client: s.Client, names: nil, stop: func() {}, wg: sync.WaitGroup{}}
	spec.Env = maps.Clone(spec.Env)
	if spec.Env == nil {
		spec.Env = map[string]string{}
	}
	if token := spec.Env[ClaudeTokenEnv]; token != "" {
		delete(spec.Env, ClaudeTokenEnv)
		spec.Env[APIDirectEnv] = "1"
		err := js.create(ctx, openshell.ProviderSpec{
			Name: sandbox + "-claude", Type: claudeProfile, CustomProfile: false,
			Credentials: map[string]string{ClaudeTokenEnv: token},
		})
		if err != nil {
			js.close()
			return spec, nil, err
		}
	}
	if err := s.attachBoard(ctx, sandbox, spec, js); err != nil {
		js.close()
		return spec, nil, err
	}
	if err := s.attachMCP(ctx, sandbox, spec, js); err != nil {
		js.close()
		return spec, nil, err
	}
	return spec, js, nil
}

// attachBoard gives the sandbox the board through a provider when the job's proxy
// knows one. A token the board will not mint leaves it on the proxy's /mcp route,
// which fails each request with the same reason.
func (s *OpenShellSandbox) attachBoard(
	ctx context.Context,
	sandbox string,
	spec SandboxSpec,
	js *jobSecrets,
) error {
	src, ok := spec.Proxy.(boardSource)
	if !ok || src.Board() == nil {
		return nil
	}
	board := src.Board()
	u, err := url.Parse(board.URL)
	if err != nil || u.Hostname() == "" {
		return fmt.Errorf("board endpoint %q: not a URL", board.URL)
	}
	token, err := board.Token(ctx)
	if err != nil {
		return nil //nolint:nilerr // see above
	}
	err = s.attachServer(ctx, js, boardProfile(u, s.BoardTools), sandbox+"-board",
		BoardTokenEnv, token, board.Token)
	if err != nil {
		return err
	}
	spec.Env[BoardURLEnv] = board.URL
	return nil
}

// attachMCP gives the sandbox each public MCP server of the job's proxy through a
// provider like the board's. A server that is not https, or whose token cannot be
// had, stays on the proxy's /mcp-<name> route.
func (s *OpenShellSandbox) attachMCP(
	ctx context.Context,
	sandbox string,
	spec SandboxSpec,
	js *jobSecrets,
) error {
	src, ok := spec.Proxy.(mcpSource)
	if !ok {
		return nil
	}
	for _, srv := range src.MCPServers() {
		u, err := url.Parse(srv.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" {
			continue
		}
		token, err := srv.Token(ctx)
		if err != nil {
			continue
		}
		key := strings.ToUpper(strings.ReplaceAll(srv.Name, "-", "_"))
		tokenEnv := MCPTokenEnvPrefix + key
		err = s.attachServer(ctx, js,
			mcpProfile(mcpPrefix+srv.Name, srv.Name, tokenEnv, u, nil),
			sandbox+"-mcp-"+srv.Name, tokenEnv, token, srv.Token)
		if err != nil {
			return err
		}
		spec.Env[MCPURLEnvPrefix+key] = srv.URL
	}
	return nil
}

// attachServer imports profile, stores token in a provider of it named name and keeps
// the token current from next.
func (s *OpenShellSandbox) attachServer(
	ctx context.Context,
	js *jobSecrets,
	profile *pb.ProviderProfile,
	name, tokenEnv, token string,
	next func(context.Context) (string, error),
) error {
	if err := s.Client.ImportProfile(ctx, profile); err != nil {
		return err
	}
	err := js.create(ctx, openshell.ProviderSpec{
		Name: name, Type: profile.GetId(), CustomProfile: true,
		Credentials: map[string]string{tokenEnv: token},
	})
	if err != nil {
		return err
	}
	js.refresh(name, tokenEnv, token, next)
	return nil
}

func (j *jobSecrets) create(ctx context.Context, p openshell.ProviderSpec) error {
	if err := j.client.CreateProvider(ctx, p); err != nil {
		return err
	}
	j.names = append(j.names, p.Name)
	return nil
}

// refresh keeps a provider's token current for as long as the sandbox lives.
func (j *jobSecrets) refresh(
	name, tokenEnv, token string,
	source func(context.Context) (string, error),
) {
	ctx, cancel := context.WithCancel(context.Background())
	prev := j.stop
	j.stop = func() { prev(); cancel() }
	j.wg.Add(1)
	go func() {
		defer j.wg.Done()
		tick := time.NewTicker(boardRefresh)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			next, err := source(ctx)
			if err != nil || next == token {
				continue
			}
			err = j.client.UpdateProviderCredentials(ctx, name,
				map[string]string{tokenEnv: next})
			if err == nil {
				token = next
			}
		}
	}()
}

// close stops the refreshing and removes the providers.
func (j *jobSecrets) close() {
	j.stop()
	j.wg.Wait()
	for _, n := range j.names {
		_ = j.client.DeleteProvider(context.WithoutCancel(context.Background()), n)
	}
}

var nonID = regexp.MustCompile(`[^a-z0-9]+`)

// boardProfile is the provider profile of a board at u: its MCP endpoint is
// inspected, so the gateway can write the token into the request, and the tools
// a job may call are narrowed to tools when it lists any.
func boardProfile(u *url.URL, tools []string) *pb.ProviderProfile {
	host := u.Hostname()
	id := boardPrefix + strings.Trim(nonID.ReplaceAllString(host, "-"), "-")
	return mcpProfile(id, "wardcase board ("+host+")", BoardTokenEnv, u, tools)
}

// mcpProfile is the provider profile of an MCP endpoint at u whose bearer token is
// the variable tokenEnv.
func mcpProfile(
	id, display, tokenEnv string, u *url.URL, tools []string,
) *pb.ProviderProfile {
	host := u.Hostname()
	port := uint32(httpsPort)
	allowAll := true
	ep := &sandboxv1.NetworkEndpoint{
		Host: host, Port: port, Protocol: "mcp",
		Enforcement: sandboxv1.NetworkEnforcementMode_NETWORK_ENFORCEMENT_MODE_ENFORCE,
		Path:        strings.TrimRight(u.Path, "/") + "/**",
		Mcp:         &sandboxv1.McpOptions{AllowAllKnownMcpMethods: &allowAll},
	}
	if len(tools) > 0 {
		ep.Rules = []*sandboxv1.L7Rule{{Allow: &sandboxv1.L7Allow{
			Method: "tools/call",
			Params: map[string]*sandboxv1.L7QueryMatcher{"name": {Any: tools}},
		}}}
	}
	return &pb.ProviderProfile{
		Id:          id,
		DisplayName: display,
		Credentials: []*pb.ProviderProfileCredential{{
			Name: "token", EnvVars: []string{tokenEnv}, Required: true,
			AuthStyle: "bearer", HeaderName: "Authorization",
		}},
		Endpoints: []*sandboxv1.NetworkEndpoint{ep},
		Binaries:  []*sandboxv1.NetworkBinary{{Path: anyBinary}},
	}
}
