package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"

	"tools.xdoubleu.com/factory-runner/internal/runner"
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

// hostGitToken is the password the host's own git has for github.com: the
// credential its mirror fetches with, which the proxy's git route hands to a
// sandbox that clones for itself.
func hostGitToken(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "credential", "fill")
	cmd.Stdin = strings.NewReader("protocol=https\nhost=github.com\n\n")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("the host has no git credential for github.com: %w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if pass, ok := strings.CutPrefix(line, "password="); ok && pass != "" {
			return "Basic " + base64.StdEncoding.EncodeToString(
				[]byte("x-access-token:"+pass)), nil
		}
	}
	return "", errors.New("the host has no git credential for github.com")
}

// gitRoute lets a sandbox fetch (never push) from GitHub through the proxy.
func gitRoute() runner.CredentialRoute {
	return runner.CredentialRoute{
		Name: "git", Host: "github.com", Token: hostGitToken, Rejected: nil,
		Allow: []string{"GET /**/info/refs", "POST /**/git-upload-pack"}, Deny: nil,
	}
}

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
		Credentials: append(slices.Clone(creds), gitRoute()),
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
