package ward

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"

	"tools.xdoubleu.com/wardcase/vm"
)

// Credentials are device configuration (config.toml's [[credential]]): an API host
// whose requests the egress proxy signs with a session borrowed from a host CLI, so
// the VM's CLI works but never holds the token. The VM gets a placeholder.

// SourceGH reads the token from `gh auth token` on the host.
const SourceGH = "gh"

// CredentialConfig is one credential of the device.
type CredentialConfig struct {
	// Name is the route's name, /cred-<name>/.
	Name string `toml:"name"`
	// Host is the API host, like api.github.com.
	Host string `toml:"host"`
	// Source is where the session comes from: "gh".
	Source string `toml:"source"`
	// Allow and Deny are rules "METHOD /path-glob"; a request needs an Allow match
	// and no Deny match. No Allow means reads only (GET and HEAD of anything).
	Allow []string `toml:"allow"`
	Deny  []string `toml:"deny"`
	// Jobs says whether headless jobs get the credential too.
	Jobs bool `toml:"jobs"`
}

// ErrNotSignedIn says a credential's source has no session.
var ErrNotSignedIn = errors.New("not signed in")

// CredentialProvider hands out the token of a configured credential. The host-CLI
// provider is the default; a caller may plug in server-minted tokens.
type CredentialProvider interface {
	// Token returns the credential's token, or an error wrapping ErrNotSignedIn.
	Token(ctx context.Context, c CredentialConfig) (string, error)
	// Reject drops a token the API refused, so the next request reads it again.
	Reject(c CredentialConfig)
}

// RunFunc runs a host command and returns its stdout.
type RunFunc func(ctx context.Context, name string, args ...string) (string, error)

// HostCLIProvider reads sessions from the host's CLIs, keeping each in memory.
type HostCLIProvider struct {
	// Run runs host commands; nil means exec.
	Run RunFunc

	mu    sync.Mutex
	cache map[string]string
}

// NewHostCLIProvider is the default provider.
func NewHostCLIProvider(run RunFunc) *HostCLIProvider {
	return &HostCLIProvider{Run: run, mu: sync.Mutex{}, cache: map[string]string{}}
}

func execRun(ctx context.Context, name string, args ...string) (string, error) {
	path, err := LookHost(name)
	if err != nil {
		return "", err
	}
	out, err := exec.CommandContext(ctx, path, args...).Output()
	return string(out), err
}

// Token implements CredentialProvider.
func (p *HostCLIProvider) Token(
	ctx context.Context, c CredentialConfig,
) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if t := p.cache[c.Name]; t != "" {
		return t, nil
	}
	if c.Source != SourceGH {
		return "", fmt.Errorf("credential %s: unknown source %q", c.Name, c.Source)
	}
	run := p.Run
	if run == nil {
		run = execRun
	}
	out, err := run(ctx, "gh", "auth", "token", "--hostname", ghHost(c.Host))
	tok := strings.TrimSpace(out)
	if errors.Is(err, ErrCLINotFound) {
		return "", fmt.Errorf("credential %s: %w", c.Name, err)
	}
	if err != nil || tok == "" {
		return "", fmt.Errorf("credential %s: gh has no session (gh auth login): %w",
			c.Name, ErrNotSignedIn)
	}
	p.cache[c.Name] = tok
	return tok, nil
}

// Reject implements CredentialProvider.
func (p *HostCLIProvider) Reject(c CredentialConfig) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.cache, c.Name)
}

// ghHost is the host gh knows the API host as.
func ghHost(apiHost string) string {
	if apiHost == "api.github.com" {
		return "github.com"
	}
	return strings.TrimPrefix(apiHost, "api.")
}

func (c Config) validateCredentials() error {
	seen := map[string]bool{}
	for _, cr := range c.Credential {
		if !vm.CredentialName(cr.Name) {
			return fmt.Errorf("credential: %q is not a name (lower-case letters, digits "+
				"and dashes)", cr.Name)
		}
		if seen[cr.Name] {
			return fmt.Errorf("credential: %q is listed twice", cr.Name)
		}
		seen[cr.Name] = true
		if cr.Host == "" || strings.ContainsAny(cr.Host, "/@: ") {
			return fmt.Errorf("credential %s: host %q must be a bare host name",
				cr.Name, cr.Host)
		}
		if cr.Source != SourceGH {
			return fmt.Errorf("credential %s: source %q must be %q", cr.Name,
				cr.Source, SourceGH)
		}
		for _, rule := range slices.Concat(cr.Allow, cr.Deny) {
			if !vm.ValidRule(rule) {
				return fmt.Errorf("credential %s: rule %q must be \"METHOD /path-glob\"",
					cr.Name, rule)
			}
		}
	}
	return nil
}

// CredentialRoutes is the proxy routes for the given credentials, and the names of
// the ones whose source has no session. Headless runs get only credentials with jobs
// set. A credential with no session is left out, and its name reported.
func CredentialRoutes(
	ctx context.Context, configured []CredentialConfig, p CredentialProvider,
	headless bool,
) ([]vm.CredentialRoute, []string) {
	routes, missing := credentialRoutes(ctx, configured, p, headless)
	names := make([]string, 0, len(missing))
	for _, m := range missing {
		names = append(names, m.name)
	}
	return routes, names
}

type missingCredential struct {
	name string
	err  error
}

func credentialRoutes(
	ctx context.Context, configured []CredentialConfig, p CredentialProvider,
	headless bool,
) ([]vm.CredentialRoute, []missingCredential) {
	var routes []vm.CredentialRoute
	var missing []missingCredential
	for _, c := range configured {
		if headless && !c.Jobs {
			continue
		}
		if _, err := p.Token(ctx, c); errors.Is(err, ErrNotSignedIn) ||
			errors.Is(err, ErrCLINotFound) {
			missing = append(missing, missingCredential{name: c.Name, err: err})
			continue
		}
		allow := c.Allow
		if len(allow) == 0 {
			allow = []string{"GET /**", "HEAD /**"}
		}
		routes = append(routes, vm.CredentialRoute{
			Name: c.Name, Host: c.Host,
			Token:    func(ctx context.Context) (string, error) { return p.Token(ctx, c) },
			Rejected: func() { p.Reject(c) },
			Allow:    allow, Deny: c.Deny,
		})
	}
	return routes, missing
}

// addCredentials puts the configured credentials with a session on the proxy and
// tells the VM their names and placeholders; the ones without a session are named
// on Notes and in the run's report.
func (r *Runner) addCredentials(
	ctx context.Context, egress *vm.EgressConfig, env map[string]string,
	headless bool, repo RepoConfig,
) {
	allowed, unknown := repo.narrowCredentials(r.Config.Credential)
	for _, name := range unknown {
		fmt.Fprintf(r.Notes, "wardcase: the repo lists credential %s, which the device "+
			"does not configure\n", name)
	}
	p := r.Credentials
	if p == nil {
		p = NewHostCLIProvider(nil)
	}
	routes, missing := credentialRoutes(ctx, allowed, p, headless)
	egress.Credentials = append(egress.Credentials, routes...)
	r.addHostGit(egress)
	names := make([]string, 0, len(routes))
	for _, c := range routes {
		names = append(names, c.Name)
		if sourceOf(allowed, c.Name) == SourceGH {
			env["GH_TOKEN"] = vm.CredentialPlaceholder
		}
	}
	slices.Sort(names)
	if len(names) > 0 {
		env[vm.CredentialsEnv] = strings.Join(names, " ")
	}
	missingNames := make([]string, 0, len(missing))
	for _, m := range missing {
		missingNames = append(missingNames, m.name)
		if errors.Is(m.err, ErrCLINotFound) {
			fmt.Fprintf(r.Notes, "wardcase: credential %s: %v; the session runs "+
				"without it\n", m.name, m.err)
			continue
		}
		fmt.Fprintf(r.Notes, "wardcase: credential %s is not signed in on the host "+
			"(gh auth login); the session runs without it\n", m.name)
	}
	r.noteMissing(missingNames)
}

func sourceOf(configured []CredentialConfig, name string) string {
	for _, c := range configured {
		if c.Name == name {
			return c.Source
		}
	}
	return ""
}

// noteMissing records credentials a run lacked, for the run's report.
func (r *Runner) noteMissing(names []string) {
	if r.creds == nil {
		return
	}
	r.creds.mu.Lock()
	defer r.creds.mu.Unlock()
	for _, n := range names {
		if !slices.Contains(r.creds.missing, n) {
			r.creds.missing = append(r.creds.missing, n)
		}
	}
}

// credLog collects the credentials RunSession's runs lacked.
type credLog struct {
	mu      sync.Mutex
	missing []string
}

func (l *credLog) names() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.missing)
}

// addHostGit gives a sandbox that clones for itself (OpenShell, no host mounts)
// the git route, which fetches with the host's own credential.
func (r *Runner) addHostGit(egress *vm.EgressConfig) {
	if _, ok := r.Box.(*vm.OpenShellSandbox); ok {
		egress.Credentials = append(egress.Credentials, vm.HostGitRoute())
	}
}
