package runner_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func TestTheJobProxyRefusesABadUpstream(t *testing.T) {
	cfg := runner.EgressConfig{
		Audit:       nil,
		Credentials: nil,
		Providers: []runner.ProviderRoute{{
			Name: "anthropic", Kind: runner.ProviderAnthropic, URL: "not a url",
			Key: nil, KeyHeader: "",
		}},
		Server: "", MCPToken: nil, MCPServers: nil,
		MCPRejected: nil, Transport: nil, GoProxy: "", NPM: "", RubyGems: "",
		NixCache: "", NixSrc: "", GoVuln: "", Log: nil, FetchHosts: nil, Dial: nil,
	}
	_, err := runner.NewEgressProxy(cfg)
	require.ErrorContains(t, err, "egress route provider-anthropic")
}
