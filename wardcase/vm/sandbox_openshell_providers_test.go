package vm_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/internal/openshell/openshelltest"
	"tools.xdoubleu.com/wardcase/vm"
)

const (
	realClaude = "sk-ant-oat-real-claude-token"
	realBoard  = "real-board-token-1"
)

func boardProxy(
	t *testing.T,
	token func(context.Context) (string, error),
) *vm.EgressProxy {
	t.Helper()
	p, err := vm.NewEgressProxy(vm.EgressConfig{ //nolint:exhaustruct // the rest is zero
		Server: "https://tools.example.com/api", MCPToken: token,
	})
	require.NoError(t, err)
	return p
}

func providerJob(t *testing.T, run string, proxy vm.ProxyListener) vm.SandboxSpec {
	t.Helper()
	spec := jobSpec(t, run)
	spec.Env[vm.ClaudeTokenEnv] = realClaude
	spec.Proxy = proxy
	return spec
}

func TestJobSecretsGoToProvidersAndTheSandboxHoldsNone(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{ //nolint:exhaustruct // the rest is zero
		Client: c, Image: "img", BoardTools: []string{"factory_*"},
	}
	proxy := boardProxy(t, func(context.Context) (string, error) { return realBoard, nil })
	s, err := box.Open(context.Background(), providerJob(t, "prov1", proxy))
	require.NoError(t, err)

	require.Len(t, fake.Created, 1)
	sb := fake.Created[0]
	name := sb.GetName()
	assert.ElementsMatch(t, []string{name + "-claude", name + "-board"},
		sb.GetSpec().GetProviders())

	claude := fake.Providers[name+"-claude"]
	assert.Equal(t, "claude-code", claude.GetType())
	assert.Equal(t, realClaude, claude.GetCredentials()[vm.ClaudeTokenEnv])

	board := fake.Providers[name+"-board"]
	assert.Equal(t, realBoard, board.GetCredentials()[vm.BoardTokenEnv])
	require.Len(t, fake.Profiles, 1)
	profile := fake.Profiles[0]
	assert.Equal(t, profile.GetId(), board.GetType())
	assert.Equal(t, "wardcase-board-tools-example-com", profile.GetId())
	// The gateway refuses a bearer credential that names no header.
	assert.Equal(t, "Authorization", profile.GetCredentials()[0].GetHeaderName())
	ep := profile.GetEndpoints()[0]
	assert.Equal(t, "tools.example.com", ep.GetHost())
	assert.Equal(t, "mcp", ep.GetProtocol())
	assert.Equal(t, "/api/apps/mcp/**", ep.GetPath())
	assert.True(t, ep.GetMcp().GetAllowAllKnownMcpMethods())
	require.Len(t, ep.GetRules(), 1)
	assert.Equal(t, "tools/call", ep.GetRules()[0].GetAllow().GetMethod())
	assert.Equal(t, []string{"factory_*"},
		ep.GetRules()[0].GetAllow().GetParams()["name"].GetAny())

	env := sb.GetSpec().GetEnvironment()
	assert.NotContains(t, env, vm.ClaudeTokenEnv)
	assert.Equal(t, "1", env[vm.APIDirectEnv])
	assert.Equal(t, "https://tools.example.com/api/apps/mcp", env[vm.BoardURLEnv])
	for _, v := range env {
		assert.NotContains(t, v, realClaude)
		assert.NotContains(t, v, realBoard)
	}
	_, err = s.Exec(context.Background(), []string{"a"}, "", nil)
	require.Error(t, err) // the fake sandbox has nothing to take over
	for _, e := range fake.Exec {
		for _, v := range e.GetEnvironment() {
			assert.NotContains(t, v, realClaude)
		}
		assert.NotContains(t, strings.Join(e.GetCommand(), " "), realClaude)
		assert.NotContains(t, string(e.GetStdin()), realClaude)
	}

	s.Close()
	assert.Empty(t, fake.Providers)
	assert.ElementsMatch(t, []string{name + "-claude", name + "-board"},
		fake.ProviderDeleted)
}

func TestTheBoardTokenIsRotatedInItsProvider(t *testing.T) {
	defer vm.BoardRefreshForTest(5 * time.Millisecond)()
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{Client: c, Image: "img"} //nolint:exhaustruct // zero
	var calls atomic.Int32
	proxy := boardProxy(t, func(context.Context) (string, error) {
		if calls.Add(1) == 1 {
			return realBoard, nil
		}
		return "real-board-token-2", nil
	})
	s, err := box.Open(context.Background(), providerJob(t, "prov2", proxy))
	require.NoError(t, err)
	defer s.Close()

	name := fake.Created[0].GetName() + "-board"
	require.Eventually(t, func() bool {
		fake.Mu.Lock()
		defer fake.Mu.Unlock()
		return fake.Providers[name].GetCredentials()[vm.BoardTokenEnv] ==
			"real-board-token-2"
	}, 5*time.Second, 5*time.Millisecond)
}

func TestABoardThatWillNotMintLeavesTheSandboxOnTheProxy(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{Client: c, Image: "img"} //nolint:exhaustruct // zero
	proxy := boardProxy(t, func(context.Context) (string, error) {
		return "", errors.New("board down")
	})
	spec := providerJob(t, "prov3", proxy)
	delete(spec.Env, vm.ClaudeTokenEnv)
	s, err := box.Open(context.Background(), spec)
	require.NoError(t, err)
	defer s.Close()

	assert.Empty(t, fake.Created[0].GetSpec().GetProviders())
	assert.NotContains(t, fake.Created[0].GetSpec().GetEnvironment(), vm.BoardURLEnv)
	assert.Empty(t, fake.Profiles)
}

func TestAFailedOpenRemovesTheJobsProviders(t *testing.T) {
	c, fake := openshelltest.Start(t)
	box := &vm.OpenShellSandbox{Client: c, Image: "img"} //nolint:exhaustruct // zero
	spec := jobSpec(t, "prov4")
	spec.Env[vm.ClaudeTokenEnv] = realClaude
	// The sandbox fails to come up after its provider was stored.
	fake.Failing = true
	_, err := box.Open(context.Background(), spec)
	require.Error(t, err)
	assert.Empty(t, fake.Providers, "the job's secrets do not outlive a failed open")
}

func TestAProviderTheGatewayRefusesFailsOpen(t *testing.T) {
	c, fake := openshelltest.Start(t)
	box := &vm.OpenShellSandbox{Client: c, Image: "img"} //nolint:exhaustruct // zero
	spec := jobSpec(t, "refused")
	spec.Env[vm.ClaudeTokenEnv] = realClaude
	_, err := box.Open(context.Background(), spec)
	require.ErrorContains(t, err, "create provider")
	assert.Empty(t, fake.Created, "no sandbox without its secrets")
	assert.Empty(t, fake.Providers)
}

func TestABoardProviderTheGatewayRefusesFailsOpen(t *testing.T) {
	c, fake := openshelltest.Start(t)
	box := &vm.OpenShellSandbox{Client: c, Image: "img"} //nolint:exhaustruct // zero
	proxy := boardProxy(t, func(context.Context) (string, error) { return realBoard, nil })
	spec := providerJob(t, "prov5", proxy)
	delete(spec.Env, vm.ClaudeTokenEnv)
	spec.Env["WARDCASE_RUN"] = "refused"
	_, err := box.Open(context.Background(), spec)
	require.ErrorContains(t, err, "create provider")
	assert.Empty(t, fake.Providers)
}

func mcpServer(name, url, token string, err error) vm.MCPServer {
	return vm.MCPServer{
		Name: name, URL: url, Rejected: nil,
		Token: func(context.Context) (string, error) { return token, err },
	}
}

func TestPublicMCPServersGoThroughProvidersToo(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{Client: c, Image: "img"} //nolint:exhaustruct // zero
	p, err := vm.NewEgressProxy(vm.EgressConfig{         //nolint:exhaustruct // zero
		Server: "https://tools.example.com/api",
		MCPServers: []vm.MCPServer{
			mcpServer("my-docs", "https://docs.example.org/mcp", "docs-tok", nil),
			mcpServer("down", "https://down.example.org/mcp", "", errors.New("no")),
			mcpServer("plain", "http://127.0.0.1:9/mcp", "t", nil),
		},
	})
	require.NoError(t, err)
	spec := providerJob(t, "prov6", p)
	delete(spec.Env, vm.ClaudeTokenEnv)
	s, err := box.Open(context.Background(), spec)
	require.NoError(t, err)
	defer s.Close()

	name := fake.Created[0].GetName()
	assert.ElementsMatch(t, []string{name + "-mcp-my-docs"},
		fake.Created[0].GetSpec().GetProviders())
	prov := fake.Providers[name+"-mcp-my-docs"]
	assert.Equal(t, "wardcase-mcp-my-docs", prov.GetType())
	assert.Equal(t, "docs-tok", prov.GetCredentials()["WARDCASE_MCP_TOKEN_MY_DOCS"])
	require.Len(t, fake.Profiles, 1)
	ep := fake.Profiles[0].GetEndpoints()[0]
	assert.Equal(t, "docs.example.org", ep.GetHost())
	assert.Equal(t, "/mcp/**", ep.GetPath())
	env := fake.Created[0].GetSpec().GetEnvironment()
	assert.Equal(t, "https://docs.example.org/mcp", env["WARDCASE_MCP_URL_MY_DOCS"])
	assert.NotContains(t, env, "WARDCASE_MCP_URL_DOWN")
	assert.NotContains(t, env, "WARDCASE_MCP_URL_PLAIN")
}
