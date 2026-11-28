package ward

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// repoConfigPath is the repo file, relative to the session's checkout.
const repoConfigPath = ".wardcase/config.toml"

// RepoConfig narrows what the device gives a session. It only names things the
// device configures: a repo never defines a server, URL or credential, so repo
// content (which an agent's PR can change) can't add an egress route.
type RepoConfig struct {
	// MCP lists the device's MCP servers the session gets; nil (key absent) is all.
	MCP *[]string `toml:"mcp"`
	// Credentials lists the device's credentials the session gets; nil is all.
	Credentials *[]string `toml:"credentials"`
	// Plugins lists "marketplace/plugin" names; validated, not yet applied.
	Plugins *[]string `toml:"plugins"`
}

func noRepoConfig() RepoConfig {
	return RepoConfig{MCP: nil, Credentials: nil, Plugins: nil}
}

// LoadRepoConfig reads .wardcase/config.toml of the checkout; a missing file
// narrows nothing.
func LoadRepoConfig(checkout string) (RepoConfig, error) {
	path := filepath.Join(checkout, repoConfigPath)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return noRepoConfig(), nil
	}
	if err != nil {
		return noRepoConfig(), fmt.Errorf("read %s: %w", path, err)
	}
	var cfg RepoConfig
	meta, err := toml.Decode(string(data), &cfg)
	if err != nil {
		return noRepoConfig(), fmt.Errorf("parse %s: %w", path, err)
	}
	if undecoded := meta.Undecoded(); len(undecoded) > 0 {
		return noRepoConfig(), fmt.Errorf("%s: %s is not allowed; a repo file only lists "+
			"names (mcp, credentials, plugins), servers belong in the device config",
			path, undecoded[0])
	}
	if cfg.Plugins != nil {
		for _, p := range *cfg.Plugins {
			if m, name, ok := strings.Cut(p, "/"); !ok || m == "" || name == "" {
				return noRepoConfig(), fmt.Errorf("%s: plugin %q must be marketplace/plugin",
					path, p)
			}
		}
	}
	return cfg, nil
}

// narrow is the configured servers the repo allows, and the listed names the
// device doesn't have.
func (c RepoConfig) narrow(servers []MCPConfig) ([]MCPConfig, []string) {
	return narrowNames(c.MCP, servers, func(s MCPConfig) string { return s.Name })
}

// narrowCredentials is narrow for credentials.
func (c RepoConfig) narrowCredentials(
	creds []CredentialConfig,
) ([]CredentialConfig, []string) {
	return narrowNames(c.Credentials, creds,
		func(s CredentialConfig) string { return s.Name })
}

func narrowNames[T any](
	listed *[]string, items []T, name func(T) string,
) ([]T, []string) {
	if listed == nil {
		return items, nil
	}
	var kept []T
	for _, it := range items {
		if slices.Contains(*listed, name(it)) {
			kept = append(kept, it)
		}
	}
	var unknown []string
	for _, n := range *listed {
		if !slices.ContainsFunc(items, func(it T) bool { return name(it) == n }) {
			unknown = append(unknown, n)
		}
	}
	return kept, unknown
}
