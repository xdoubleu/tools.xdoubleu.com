package ward_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/internal/ward"
	"tools.xdoubleu.com/wardcase/vm"
)

// hostHarness puts an executable named name first on PATH.
func hostHarness(t *testing.T, name string) {
	t.Helper()
	dir := t.TempDir()
	script := []byte("#!/bin/sh\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), script, 0o700))
	t.Setenv("PATH", dir)
}

// execOnce runs Exec and returns the command the host harness was started with and
// what its rendered files and the loopback proxy looked like while it ran.
func execOnce(
	t *testing.T, f *fixture, harness string, args ...string,
) (ward.HostCommand, map[string]string, int) {
	t.Helper()
	var got ward.HostCommand
	files := map[string]string{}
	status := 0
	f.r.HostRun = func(_ context.Context, c ward.HostCommand) (int, error) {
		got = c
		for _, a := range append([]string{os.Getenv("OPENCODE_CONFIG")}, c.Args...) {
			if data, err := os.ReadFile(a); err == nil {
				files[filepath.Base(a)] = string(data)
			}
		}
		for _, kv := range c.Env {
			if v, ok := strings.CutPrefix(kv, "OPENCODE_CONFIG="); ok {
				data, err := os.ReadFile(v)
				require.NoError(t, err)
				files["opencode.json"] = string(data)
			}
			if v, ok := strings.CutPrefix(kv, "WARDCASE_PROXY="); ok {
				resp, err := http.Get(v + "/nothing")
				require.NoError(t, err)
				status = resp.StatusCode
				_ = resp.Body.Close()
			}
		}
		return 7, nil
	}
	code, err := f.r.Exec(context.Background(), ward.Request{
		Dir: "/w", Harness: harness, Args: args, Print: false, InPlace: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 7, code)
	return got, files, status
}

func TestExecStartsTheHostClaudeWithTheDeviceMCPServersBehindTheProxy(t *testing.T) {
	hostHarness(t, "claude")
	mock := newFakeMCP(t)
	fx, store := mcpFixture(t, mock, false)
	login(t, mock, store)

	cmd, files, status := execOnce(t, fx, "claude", "--resume")

	assert.Equal(t, "/w", cmd.Dir)
	require.Len(t, cmd.Args, 5)
	assert.Equal(t, []string{"--mcp-config", "--settings"},
		[]string{cmd.Args[0], cmd.Args[2]})
	assert.Equal(t, "--resume", cmd.Args[4])
	assert.Contains(t, files["mcp.json"], `"fake":{"type":"http","url":"http://127.0.0.1:`)
	assert.Contains(t, files["mcp.json"], `/mcp-fake"`)
	assert.NotContains(t, files["mcp.json"], "access-")
	assert.NotContains(t, files["mcp.json"], "refresh-")
	assert.JSONEq(t, `{"extraKnownMarketplaces":{},"enabledPlugins":{}}`,
		files["settings.json"])
	assert.Equal(t, http.StatusForbidden, status, "the proxy answers on the loopback")
	_, err := os.Stat(cmd.Args[1])
	assert.True(t, os.IsNotExist(err), "the rendered config is removed afterwards")
}

func TestExecStartsTheHostOpenCodeOnTheProxyWithoutItsKey(t *testing.T) {
	hostHarness(t, "opencode")
	mock := newFakeMCP(t)
	fx, store := mcpFixture(t, mock, false)
	login(t, mock, store)
	fx.r.Config.OpenCode = ward.OpenCodeConfig{Model: "vendor/model"}

	cmd, files, _ := execOnce(t, fx, "opencode", "-c")

	assert.Equal(t, []string{"-c"}, cmd.Args)
	var doc map[string]any
	require.NoError(t, json.Unmarshal([]byte(files["opencode.json"]), &doc))
	assert.Equal(t, "openrouter/vendor/model", doc["model"])
	assert.Contains(t, files["opencode.json"], "/provider-openrouter/v1")
	assert.Contains(t, files["opencode.json"], `/mcp-fake"`)
	assert.Contains(t, files["opencode.json"], `"oauth":false`)
	assert.NotContains(t, files["opencode.json"], "or-key")
	assert.NotContains(t, files["opencode.json"], "access-")
}

func TestExecRefusesAHarnessItCannotRunOnTheHost(t *testing.T) {
	fx := newFixture(t, ward.OverflowOff, false)
	fx.r.HostRun = func(context.Context, ward.HostCommand) (int, error) { return 0, nil }
	_, err := fx.r.Exec(context.Background(), ward.Request{
		Dir: "/w", Harness: "codex", Args: nil, Print: false, InPlace: true,
	})
	require.ErrorContains(t, err, "claude or opencode")
}

func TestExecOpenCodeNeedsAModelAndItsSecret(t *testing.T) {
	hostHarness(t, "opencode")
	fx := newFixture(t, ward.OverflowOff, false)
	fx.r.HostRun = func(context.Context, ward.HostCommand) (int, error) { return 0, nil }
	fx.r.Config.OpenCode = ward.OpenCodeConfig{Model: ""}
	req := ward.Request{
		Dir: "/w", Harness: "opencode", Args: nil, Print: false, InPlace: true,
	}
	_, err := fx.r.Exec(context.Background(), req)
	require.ErrorContains(t, err, "harness.opencode.model")

	fx.r.Config.OpenCode = ward.OpenCodeConfig{Model: "vendor/model"}
	fx.r.Secrets = memSecrets{}
	_, err = fx.r.Exec(context.Background(), req)
	require.ErrorContains(t, err, "wardcase secret set")
}

func TestLoopbackIsOnlyForTheHostsOwnProxy(t *testing.T) {
	p, err := vm.NewEgressProxy(vm.EgressConfig{Audit: nil,
		Server: "", MCPToken: nil, Providers: nil, MCPServers: nil, Credentials: nil,
		MCPRejected: nil, Transport: nil, GoProxy: "", NPM: "", RubyGems: "", NixCache: "",
		NixSrc: "", GoVuln: "", Log: nil, FetchHosts: nil, Dial: nil,
	})
	require.NoError(t, err)
	_, _, err = p.Listen("127.0.0.1", 0)
	require.Error(t, err, "a VM's gateway is never the loopback")
	stop, addr, err := p.ListenLoopback()
	require.NoError(t, err)
	defer stop()
	assert.True(t, strings.HasPrefix(addr, "127.0.0.1:"))
}

func TestAProxyThatCannotBindIsAnError(t *testing.T) {
	p, err := vm.NewEgressProxy(vm.EgressConfig{Audit: nil,
		Server: "", MCPToken: nil, Providers: nil, MCPServers: nil, Credentials: nil,
		MCPRejected: nil, Transport: nil, GoProxy: "", NPM: "", RubyGems: "", NixCache: "",
		NixSrc: "", GoVuln: "", Log: nil, FetchHosts: nil, Dial: nil,
	})
	require.NoError(t, err)
	_, _, err = p.Listen("192.0.2.1", 8118)
	require.ErrorContains(t, err, "egress proxy")
}
