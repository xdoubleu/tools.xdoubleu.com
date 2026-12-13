package local

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"

	"tools.xdoubleu.com/wardcase/session"
	"tools.xdoubleu.com/wardcase/vm"
	"tools.xdoubleu.com/wardkeep/runner"
	"tools.xdoubleu.com/wardkeep/services"
)

// Secret names the app keeps in its Keychain namespace.
const (
	secretRunnerToken = "runner-token"
	secretClaude      = "claude"
	secretOpenRouter  = "openrouter"

	runnerName = "this Mac"
)

// ImageVersion is the wardcase release whose base image jobs run in, stamped at
// build time (-X) when the config names no image.
var ImageVersion = "dev" //nolint:gochecknoglobals // set by the linker

// ErrProxyOnUIPort means the job VM's proxy would listen where the board does.
var ErrProxyOnUIPort = errors.New("the egress proxy port is the board's port")

// Secrets is where the app keeps its tokens.
type Secrets interface {
	Get(name string) (string, error)
	Set(name, value string) error
	Delete(name string) error
}

// ensureRunner returns the device token of the app's own runner, pairing one when
// the Keychain holds none the board accepts: the app is its own runner and the
// one human who approves it.
func ensureRunner(
	ctx context.Context, svc *services.Services, secrets Secrets,
) (string, error) {
	if token, err := secrets.Get(secretRunnerToken); err == nil {
		if _, authErr := svc.Runners.Authenticate(ctx, token); authErr == nil {
			return token, nil
		}
	}
	admin := uiActor()
	existing, err := svc.Runners.List(ctx, admin)
	if err != nil {
		return "", err
	}
	for i := range existing {
		if existing[i].RevokedAt == nil {
			if _, err = svc.Runners.Revoke(ctx, admin, existing[i].ID); err != nil {
				return "", err
			}
		}
	}
	_, code, err := svc.Runners.Create(ctx, admin, runnerName,
		func(context.Context) error { return nil })
	if err != nil {
		return "", err
	}
	token, _, err := svc.Runners.Pair(ctx, code, release)
	if err != nil {
		return "", err
	}
	if err = secrets.Set(secretRunnerToken, token); err != nil {
		return "", err
	}
	return token, nil
}

// mcpConfigs is the config's servers as the engine reads them.
func mcpConfigs(servers []MCPServer) []session.MCPConfig {
	out := make([]session.MCPConfig, len(servers))
	for i, s := range servers {
		out[i] = session.MCPConfig{Name: s.Name, URL: s.URL, Jobs: s.Jobs}
	}
	return out
}

// harnessFor is the harness the config's mode runs jobs on.
func harnessFor(cfg Config) runner.Harness {
	if cfg.Mode == runner.ModeOpenCode {
		return runner.OpenCode{Model: cfg.Model, Provider: ""}
	}
	return runner.ClaudeCode{Provider: ""}
}

// mode is the config's mode; anything unknown claims nothing.
func mode(cfg Config) string {
	switch cfg.Mode {
	case runner.ModeClaude, runner.ModeOpenCode:
		return cfg.Mode
	default:
		return runner.ModeOff
	}
}

// secretFunc reads a stored secret, naming what is missing.
func secretFunc(secrets Secrets, name string) func() (string, error) {
	return func() (string, error) {
		v, err := secrets.Get(name)
		if err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
		return v, nil
	}
}

// checkProxyPort refuses a job VM proxy on the board's own port. The VM reaches
// only the proxy, on its network's gateway; the board listens on loopback, which
// the VM's host-only network does not route to, and no route may say otherwise.
func checkProxyPort(uiAddr string, proxyPort int) error {
	_, port, err := net.SplitHostPort(uiAddr)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", uiAddr, err)
	}
	if port == strconv.Itoa(proxyPort) {
		return fmt.Errorf("%w: %d", ErrProxyOnUIPort, proxyPort)
	}
	return nil
}

// JobOptions is what the job runner needs beyond the board and config; a new
// feature adds a field.
type JobOptions struct {
	Settings *Settings // its MCP servers reach the next job when set
	Token    string    // the paired runner's token
	DataDir  string
	Secrets  Secrets
	Exec     runner.Execer
	Log      *slog.Logger
	GitHub   *GitHubSettings // the push credentials use its App when set
}

// NewJobRunner is the claim loop over the in-process job API, running jobs in
// wardcase's VM with the device's harness settings. settings, when set, is where
// the MCP servers are read from; dataDir holds the clones. It
// returns nil when the config's mode runs no jobs.
func NewJobRunner(
	svc *services.Services, cfg Config, o JobOptions,
) (*runner.JobRunner, error) {
	settings, token, dataDir, secrets := o.Settings, o.Token, o.DataDir, o.Secrets
	exec, log, gh := o.Exec, o.Log, o.GitHub
	if mode(cfg) == runner.ModeOff {
		return nil, nil //nolint:nilnil // no runner is a valid answer
	}
	if err := checkProxyPort(cfg.ListenAddr(), vm.EgressProxyPort); err != nil {
		return nil, err
	}
	jobsDir := filepath.Join(dataDir, "jobs")
	if err := os.MkdirAll(jobsDir, dirPerm); err != nil {
		return nil, fmt.Errorf("create jobs dir: %w", err)
	}
	nixStore := filepath.Join(dataDir, "nix")
	if err := os.MkdirAll(nixStore, dirPerm); err != nil {
		return nil, fmt.Errorf("create nix store dir: %w", err)
	}
	image := cfg.Image
	if image == "" {
		image = vm.ImageRef(ImageVersion)
	}
	box := &vm.ContainerSandbox{
		Image: image, Exec: exec, Proxy: nil, ProxyPort: vm.EgressProxyPort,
		GoModCache: "", NPMCache: "", NixStore: nixStore, NixStoreMax: 0,
		CPUs: "", Memory: "", TempDir: "",
	}
	return &runner.JobRunner{
		API:     NewJobAPI(svc, 0).WithPush(pushFor(gh, exec)),
		Token:   token,
		Allowed: func() ([]string, error) { return approvedRepos(svc) },
		Git: &runner.Git{
			Dir: dataDir, RemoteURL: runner.GitHubURL, Run: nil, RunWithEnv: nil,
		},
		Sandbox:       box,
		Mode:          func() string { return mode(cfg) },
		Harness:       harnessFor(cfg),
		HarnessFor:    func(*runner.ClaimedJob) runner.Harness { return harnessFor(cfg) },
		ClaudeToken:   secretFunc(secrets, secretClaude),
		OpenRouterKey: secretFunc(secrets, secretOpenRouter),
		AuthorEmail:   runner.DefaultBotEmail,
		MCP: func() ([]runner.MCPServer, []string, error) {
			servers := mcpConfigs(cfg.MCP)
			if settings != nil {
				// Servers added or signed in from the settings page reach the next job.
				servers = settings.MCPServers()
			}
			return session.MCPServersFor(context.Background(), servers, secrets)
		},
		Paused: nil, MaxJobs: nil, PentestSecret: nil, Alert: nil,
		Credentials: nil, OpenChat: nil, DiscardChat: nil, CommitChat: nil,
		ChatOrder: nil, Activity: nil, OnLimit: nil, DiskFree: nil,
		GitHub:    runner.NewGitHubClient(),
		ServerURL: "", BoardURL: "http://" + cfg.ListenAddr(), LocalCI: false,
		PublishRetry: 0, CheckInEvery: 0, Minute: 0,
		EventsEvery: 0, NoCIGrace: 0, Preflight: nil, Remount: nil, Sleep: nil,
		Now:      nil,
		StopVMs:  box.StopRuns,
		SweepVMs: box.Sweep,
		Sessions: runner.NewSessionAPI,
		Proxy: func(
			_ *runner.ClaimedJob, servers []runner.MCPServer,
			creds []runner.CredentialRoute,
		) (runner.ProxyListener, error) {
			return vm.NewEgressProxy(vm.EgressConfig{
				Providers: []vm.ProviderRoute{
					{
						Name: "anthropic", Kind: vm.ProviderAnthropic, URL: vm.AnthropicURL,
						Key: nil, KeyHeader: "",
					},
					{
						Name: "openrouter", Kind: vm.ProviderOpenAICompatible,
						URL: vm.OpenRouterURL, Key: secretFunc(secrets, secretOpenRouter),
						KeyHeader: "",
					},
				},
				Server: "", MCPToken: nil, MCPRejected: nil, Transport: nil,
				GoProxy: "", NPM: "", RubyGems: "", NixCache: "", NixSrc: "", GoVuln: "",
				FetchHosts: nil, Dial: nil, Audit: nil,
				MCPServers:  servers,
				Credentials: creds,
				Log:         log,
			})
		},
		DataDir: dataDir,
		Secrets: []string{token},
		Log:     log,
	}, nil
}

// approvedRepos is every repo on the board: adding one there is the approval.
func approvedRepos(svc *services.Services) ([]string, error) {
	repos, err := svc.Repos.List(context.Background())
	if err != nil {
		return nil, err
	}
	names := make([]string, len(repos))
	for i := range repos {
		names[i] = repos[i].Owner + "/" + repos[i].Name
	}
	return names, nil
}

// pushFor pushes with the GitHub App when one is configured, else the host's login.
func pushFor(gh *GitHubSettings, exec runner.Execer) PushCredentials {
	login := GHLogin{Exec: exec}
	if gh == nil {
		return login
	}
	return AppOrLogin{App: gh, Login: login}
}
