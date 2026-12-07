package session

import (
	"context"
	"io"
	"os"

	"tools.xdoubleu.com/wardcase/internal/ward"
	"tools.xdoubleu.com/wardcase/vm"
)

// JobMCPServers is the device's MCP servers a headless job gets: the `[[mcp]]`
// entries of ~/.config/wardcase/config.toml marked `jobs = true` that are signed in,
// as egress proxy routes, and the names of the marked ones that are not signed in
// or whose sign-in the server no longer accepts. The
// sign-ins stay in the keychain; the proxy adds the access token.
func JobMCPServers(ctx context.Context) ([]vm.MCPServer, []string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // names itself
	}
	return JobMCPServersFrom(ctx, ward.ConfigPath(home), ward.NewKeychain())
}

// JobMCPServersFrom is JobMCPServers for the config at path and the given store.
func JobMCPServersFrom(
	ctx context.Context, path string, store ward.Secrets,
) ([]vm.MCPServer, []string, error) {
	cfg, err := ward.LoadConfig(path)
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // names the path
	}
	return ward.MCPServers(ctx, cfg.MCP, store, true)
}

// JobMCPNeedingSignIn names the `jobs = true` servers with no stored sign-in, from
// the keychain alone, for a menu to offer SignInMCP.
func JobMCPNeedingSignIn() ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err //nolint:wrapcheck // names itself
	}
	return JobMCPNeedingSignInFrom(ward.ConfigPath(home), ward.NewKeychain())
}

// JobMCPNeedingSignInFrom is JobMCPNeedingSignIn for the config at path and the
// given store.
func JobMCPNeedingSignInFrom(path string, store ward.Secrets) ([]string, error) {
	cfg, err := ward.LoadConfig(path)
	if err != nil {
		return nil, err //nolint:wrapcheck // names the path
	}
	return ward.MCPNeedingSignIn(cfg.MCP, store, true) //nolint:wrapcheck // names it
}

// SignInMCP runs the browser sign-in for the named device server, as
// `wardcase mcp login` does, and keeps it in the keychain; the next job uses it.
// open shows the sign-in URL to the user.
func SignInMCP(ctx context.Context, name string, open func(url string) error) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err //nolint:wrapcheck // names itself
	}
	cfg, err := ward.LoadConfig(ward.ConfigPath(home))
	if err != nil {
		return err //nolint:wrapcheck // names the path
	}
	return SignInMCPWith(ctx, cfg, ward.NewKeychain(), name, open)
}

// SignInMCPWith is SignInMCP for the given config and store.
func SignInMCPWith(
	ctx context.Context, cfg ward.Config, store ward.Secrets, name string,
	open func(url string) error,
) error {
	login := ward.MCPLogin{HTTP: nil, Open: open, Out: io.Discard}
	return ward.LoginMCP(ctx, cfg, store, login, name) //nolint:wrapcheck // names it
}

// JobCredentials is the device's credential routes a headless job gets: the
// `[[credential]]` entries marked `jobs = true` whose host CLI is signed in, and the
// names of the marked ones that are not. The proxy adds the session; the VM holds
// only a placeholder.
func JobCredentials(ctx context.Context) ([]vm.CredentialRoute, []string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // names itself
	}
	return JobCredentialsFrom(ctx, ward.ConfigPath(home), ward.NewHostCLIProvider(nil))
}

// JobCredentialsFrom is JobCredentials for the config at path and the given provider.
func JobCredentialsFrom(
	ctx context.Context, path string, p ward.CredentialProvider,
) ([]vm.CredentialRoute, []string, error) {
	cfg, err := ward.LoadConfig(path)
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // names the path
	}
	routes, missing := ward.CredentialRoutes(ctx, cfg.Credential, p, true)
	return routes, missing, nil
}

// MCPConfig is one MCP server of a host's configuration: Name, URL and Jobs.
type MCPConfig = ward.MCPConfig

// ErrNoSecret is what a Secrets store returns for a secret never stored.
var ErrNoSecret = ward.ErrNoSecret

// MCPServersFor is the signed-in servers among servers a headless job gets, and the
// names of the ones marked for jobs that are not, for a host that keeps its own
// config instead of wardcase's.
func MCPServersFor(
	ctx context.Context, servers []MCPConfig, store ward.Secrets,
) ([]vm.MCPServer, []string, error) {
	return ward.MCPServers(ctx, servers, store, true) //nolint:wrapcheck // names it
}

// MCPSignedIn reports whether the named server has a stored sign-in.
func MCPSignedIn(store ward.Secrets, name string) (bool, error) {
	return ward.MCPSignedIn(store, name) //nolint:wrapcheck // names it
}

// SignInMCPFor runs the browser sign-in for the named server of servers and keeps it
// in store. open shows the sign-in URL to the user.
func SignInMCPFor(
	ctx context.Context, servers []MCPConfig, store ward.Secrets, name string,
	open func(url string) error,
) error {
	cfg := ward.Config{
		Order: nil, Overflow: "", OpenCode: ward.OpenCodeConfig{Model: ""},
		Provider: nil, Harness: nil, MCP: servers, Credential: nil, Marketplace: nil,
	}
	return SignInMCPWith(ctx, cfg, store, name, open)
}

// SignOutMCP removes the named server's stored sign-in.
func SignOutMCP(store ward.Secrets, name string) error {
	return ward.LogoutMCP(store, name) //nolint:wrapcheck // names it
}
