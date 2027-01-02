package gateway_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"tools.xdoubleu.com/common/api/access"
)

type mcpTarget struct {
	Name string `yaml:"name"`
	MCP  struct {
		Host string `yaml:"host"`
	} `yaml:"mcp"`
	Policies struct {
		RequestHeaderModifier struct {
			Set map[string]string `yaml:"set"`
		} `yaml:"requestHeaderModifier"`
	} `yaml:"policies"`
}

type mcpRoute struct {
	Name      string   `yaml:"name"`
	Hostnames []string `yaml:"hostnames"`
	Policies  struct {
		Transformations struct {
			Request struct {
				Remove []string          `yaml:"remove"`
				Set    map[string]string `yaml:"set"`
			} `yaml:"request"`
		} `yaml:"transformations"`
	} `yaml:"policies"`
	Backends []struct {
		MCP *struct {
			StatefulMode string      `yaml:"statefulMode"`
			PrefixMode   string      `yaml:"prefixMode"`
			FailureMode  string      `yaml:"failureMode"`
			Targets      []mcpTarget `yaml:"targets"`
		} `yaml:"mcp"`
	} `yaml:"backends"`
}

// The MCP address fans out to one target per app, each with that app's own key.
func TestMCPHasOneTargetPerAppWithItsOwnKey(t *testing.T) {
	raw, err := os.ReadFile("../../../infra/services/gateway/config.yaml")
	require.NoError(t, err)
	var config struct {
		Binds []struct {
			Listeners []struct {
				Name   string     `yaml:"name"`
				Routes []mcpRoute `yaml:"routes"`
			} `yaml:"listeners"`
		} `yaml:"binds"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &config))
	var found *mcpRoute
	for _, listener := range config.Binds[0].Listeners {
		for i := range listener.Routes {
			if listener.Routes[i].Name == "mcp" {
				found = &listener.Routes[i]
			}
		}
	}
	require.NotNil(t, found)

	assert.Equal(t, []string{"${MCP_HOST}"}, found.Hostnames)
	assert.Contains(t, found.Policies.Transformations.Request.Remove, "x-gateway-key")
	assert.NotContains(t, string(raw), "x-token")
	assert.Equal(t, "jwt.sub", found.Policies.Transformations.Request.Set["x-user-id"])
	assert.NotContains(t, found.Policies.Transformations.Request.Set, "x-gateway-key")
	require.Len(t, found.Backends, 1)
	backend := found.Backends[0].MCP
	require.NotNil(t, backend)
	assert.Equal(t, "stateless", backend.StatefulMode)
	assert.Equal(t, "never", backend.PrefixMode)
	assert.Equal(t, "failOpen", backend.FailureMode)

	apps := []string{}
	for app := range access.Programs() {
		apps = append(apps, app)
	}
	slices.Sort(apps)
	targets := make([]string, 0, len(backend.Targets))
	for _, target := range backend.Targets {
		targets = append(targets, target.Name)
		app := strings.ToUpper(target.Name)
		assert.Equal(t,
			"http://${"+app+"_ADDRESS}/mcp", target.MCP.Host, target.Name)
		assert.Equal(t, map[string]string{
			"x-gateway-key": "${" + app + "_GATEWAY_KEY}",
		}, target.Policies.RequestHeaderModifier.Set, target.Name)
		assert.NotContains(t, []string{"factory", "tools", "obs"},
			target.Name)
	}
	assert.Equal(t, apps, targets)
	assert.NotContains(t, string(raw), "MCP_ADDRESS")
	assert.NotContains(t, string(raw), "MCP_GATEWAY_KEY")

	deploy, err := os.ReadFile("../../../infra/runtime/gateway.env")
	require.NoError(t, err)
	assert.NotContains(t, string(deploy), "MCP_ADDRESS")
	assert.NotContains(t, string(deploy), "MCP_GATEWAY_KEY")
	for _, app := range apps {
		upper := strings.ToUpper(app)
		assert.Contains(t, string(deploy), upper+"_ADDRESS="+app+":8000\n")
	}
	runtimeScript, err := os.ReadFile("../../../scripts/kamal/deploy_runtime.sh")
	require.NoError(t, err)
	assert.Contains(t, string(runtimeScript), `"${upper}_GATEWAY_KEY"`)
}
