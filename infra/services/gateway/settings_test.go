package gateway_test

import (
	"os"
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

// Open WebUI starts on both networks so Kamal can health-check it on kamal, then
// its post-app-boot hook leaves it only on its own, where Postgres has a name of
// its own and the proxy joins it too.
func TestOpenWebUIHasItsOwnNetwork(t *testing.T) {
	var deploy struct {
		Servers struct {
			Web struct {
				Options map[string]any `yaml:"options"`
			} `yaml:"web"`
		} `yaml:"servers"`
	}
	raw, err := os.ReadFile("../../../config/deploy.open-webui.yml")
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(raw, &deploy))
	assert.Equal(t, []any{"open-webui"}, deploy.Servers.Web.Options["network"])

	var compose struct {
		Services map[string]struct {
			Networks map[string]struct {
				Aliases []string `yaml:"aliases"`
			} `yaml:"networks"`
		} `yaml:"services"`
		Networks map[string]any `yaml:"networks"`
	}
	raw, err = os.ReadFile("../../../infra/postgres-compose.yml")
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(raw, &compose))
	postgres := compose.Services["postgres"]
	assert.Contains(t, postgres.Networks, "kamal")
	assert.Contains(t, postgres.Networks["open-webui"].Aliases, "open-webui-db")
	assert.Contains(t, compose.Networks, "open-webui")

	workflow, err := os.ReadFile("../../../.github/workflows/deploy-apps.yml")
	require.NoError(t, err)
	assert.Contains(t, string(workflow),
		"OPEN_WEBUI_DB_DSN: postgresql://open_webui:${{ secrets.OPEN_WEBUI_DB_PASSWORD }}"+
			"@open-webui-db:5432/open_webui")

	hook, err := os.Stat("../../../.kamal/hooks/post-app-boot")
	require.NoError(t, err)
	assert.NotZero(t, hook.Mode()&0o111)
}
