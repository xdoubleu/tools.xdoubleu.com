package main

import (
	"log/slog"
	"slices"
	"sync"

	"tools.xdoubleu.com/factory-runner/internal/runner"
	"tools.xdoubleu.com/wardcase/vm"
)

// cachedKey reads a stored secret on first use and keeps it for the job: a model
// call is many requests, and each read would start a `security` process. A failed
// read is not kept, so a key stored mid-job is picked up.
func cachedKey(secrets runner.SecretStore, name string) func() (string, error) {
	var mu sync.Mutex
	var key string
	return func() (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if key != "" {
			return key, nil
		}
		value, err := secrets.GetSecret(name)
		if err != nil {
			return "", err
		}
		key = value
		return key, nil
	}
}

// localKey is the local provider's key: local servers ignore it, the proxy needs
// one.
func localKey() (string, error) { return "local", nil }

// newJobProxy builds the egress proxy for one job: the board with the job's own
// account (a job without one reaches no board), the device's MCP servers it was
// given, OpenRouter with the stored key, and Anthropic with whatever the VM sends.
// The key is read when a request needs it, so a missing one fails that request, not
// the whole job.
func newJobProxy(
	cfg runner.Config,
	job *runner.ClaimedJob,
	secrets runner.SecretStore,
	servers []runner.MCPServer,
	creds []runner.CredentialRoute,
	log *slog.Logger,
) (*runner.EgressProxy, error) {
	pc := runner.EgressConfig{
		Audit:       nil,
		Credentials: append(slices.Clone(creds), vm.HostGitRoute()),
		Providers: []runner.ProviderRoute{
			{Name: "anthropic", Kind: runner.ProviderAnthropic, URL: runner.AnthropicURL,
				Key: nil, KeyHeader: ""},
			{Name: "openrouter", Kind: runner.ProviderOpenAICompatible,
				URL: runner.OpenRouterURL, Key: cachedKey(secrets, runner.SecretOpenRouter),
				KeyHeader: ""},
		},
		Server:      cfg.Server,
		Transport:   nil,
		MCPServers:  servers,
		MCPToken:    nil,
		MCPRejected: nil,
		GoProxy:     "", NPM: "", RubyGems: "",
		NixCache: "", NixSrc: "", GoVuln: "", FetchHosts: nil, Dial: nil,
		Log: log,
	}
	if job.Routine != "" && cfg.LocalRoutines() {
		pc.Providers = append(pc.Providers, runner.ProviderRoute{
			Name: runner.LocalProvider, Kind: runner.ProviderOpenAICompatible,
			URL: cfg.RoutineURL, Key: localKey, KeyHeader: "",
		})
	}
	if job.Routine == runner.PentestRoutine {
		pc.Audit = &runner.AuditRoutes{Prod: "", GoVuln: "", NPM: "", Interval: 0}
	}
	if job.MCPClientID != "" && job.MCPClientSecret != "" {
		source := &runner.MCPTokenSource{
			ServerURL:    cfg.Server,
			ClientID:     job.MCPClientID,
			ClientSecret: job.MCPClientSecret,
			HTTP:         nil,
			Now:          nil,
		}
		pc.MCPToken = source.Token
		pc.MCPRejected = source.Invalidate
	}
	return runner.NewEgressProxy(pc)
}
