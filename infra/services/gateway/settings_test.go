package gateway_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

// Apps only get an address that Pocket ID has checked, so it must be possible to
// have it checked.
func TestPeopleConfirmTheirAddress(t *testing.T) {
	deploy, err := os.ReadFile("../../../config/deploy.pocket-id.yml")
	require.NoError(t, err)
	assert.Regexp(t, `(?m)^    EMAIL_VERIFICATION: required$`, string(deploy))
}

// The gateway reads people and sessions through the sidecar's Pocket ID client,
// never with a personal API key. User bearer checks still go to Pocket ID.
func TestGatewayUsesTheSidecarForAdminReads(t *testing.T) {
	raw, err := os.ReadFile("config.yaml")
	require.NoError(t, err)
	text := string(raw)
	assert.NotContains(t, text, "POCKET_ID_READ_KEY")
	assert.NotContains(t, text, "x-api-key")

	var document any
	require.NoError(t, yaml.Unmarshal(raw, &document))
	adminReads, bearerReads := 0, 0
	var walk func(any)
	walk = func(node any) {
		switch value := node.(type) {
		case map[string]any:
			if extAuthz, ok := value["extAuthz"].(map[string]any); ok {
				host, _ := extAuthz["host"].(string)
				protocol, _ := extAuthz["protocol"].(map[string]any)
				httpProtocol, _ := protocol["http"].(map[string]any)
				path, _ := httpProtocol["path"].(string)
				headers, _ := httpProtocol["addRequestHeaders"].(map[string]any)
				_, sendsKey := headers["x-api-key"]
				assert.False(t, sendsKey)
				switch {
				case strings.Contains(path, "/api/admin/users/"):
					adminReads++
					assert.Equal(t, "${POCKET_ID_PROXY_ADDRESS}", host)
				case strings.Contains(path, "/api/oidc/userinfo"):
					bearerReads++
					assert.Equal(t, "${POCKET_ID_ADDRESS}", host)
				}
			}
			for _, child := range value {
				walk(child)
			}
		case []any:
			for _, child := range value {
				walk(child)
			}
		}
	}
	walk(document)
	assert.GreaterOrEqual(t, adminReads, 3)
	assert.GreaterOrEqual(t, bearerReads, 2)
}

func TestDeployUsesTheSidecarAndNoPersonalKey(t *testing.T) {
	for _, path := range []string{
		"../../../config/deploy.gateway.yml",
		"../../../config/deploy.pocket-id-proxy.yml",
		"../../../.kamal/secrets",
		"../../../.github/workflows/deploy-apps.yml",
	} {
		raw, err := os.ReadFile(path)
		require.NoError(t, err, path)
		assert.NotContains(t, string(raw), "POCKET_ID_READ_KEY", path)
		assert.NotContains(t, string(raw), "CONNECTIONS_POCKET_ID_CLIENT_ID", path)
		assert.NotContains(t, string(raw), "GATEWAY_POCKET_ID_CLIENT_ID", path)
	}

	gateway, err := os.ReadFile("../../../config/deploy.gateway.yml")
	require.NoError(t, err)
	assert.Regexp(t,
		`(?m)^    POCKET_ID_PROXY_ADDRESS: pocket-id-proxy:8080$`, string(gateway))
	assert.Regexp(t, `(?m)^    POCKET_ID_ADDRESS: pocket-id:1411$`, string(gateway))

	proxy, err := os.ReadFile("../../../config/deploy.pocket-id-proxy.yml")
	require.NoError(t, err)
	assert.Regexp(t, `(?m)^    proxy: false$`, string(proxy))
	assert.Regexp(t, `(?m)^      network-alias: pocket-id-proxy$`, string(proxy))
	assert.Regexp(t, `(?m)^    POCKET_ID_CLIENT_ID: gateway-api$`, string(proxy))
	app, err := os.ReadFile("../../../config/deploy.app.yml")
	require.NoError(t, err)
	assert.Regexp(t,
		`(?m)^    POCKET_ID_CLIENT_ID: connections-api$`, string(app))
	assert.Contains(t, string(proxy),
		"POCKET_ID_CLIENT_SECRET:GATEWAY_POCKET_ID_CLIENT_SECRET")

	workflow, err := os.ReadFile("../../../.github/workflows/deploy-apps.yml")
	require.NoError(t, err)
	assert.Contains(t, string(workflow), "Deploy pocket-id-proxy via Kamal")
	assert.Contains(t, string(workflow),
		"GATEWAY_POCKET_ID_CLIENT_SECRET: "+
			"${{ secrets.GATEWAY_POCKET_ID_CLIENT_SECRET }}")
	assert.NotContains(t, string(workflow), "GATEWAY_POCKET_ID_CLIENT_ID")
}
