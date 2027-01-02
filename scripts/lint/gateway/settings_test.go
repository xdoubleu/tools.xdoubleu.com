package gateway_test

import (
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

// Apps only get an address that Pocket ID has checked, so it must be possible to
// have it checked.
func TestPeopleConfirmTheirAddress(t *testing.T) {
	deploy, err := os.ReadFile("../../../infra/runtime/pocket-id.env")
	require.NoError(t, err)
	assert.Regexp(t, `(?m)^EMAIL_VERIFICATION=required$`, string(deploy))
}

type appNetworks struct {
	Apps             []string   `json:"apps"`
	Pairs            [][]string `json:"pairs"`
	PocketIDApps     []string   `json:"pocket_id_apps"`
	MetricsApps      []string   `json:"metrics_apps"`
	AppServicePrefix string     `json:"app_service_prefix"`
	GatewayService   string     `json:"gateway_service"`
	PocketIDService  string     `json:"pocket_id_service"`
	OpenWebUIService string     `json:"open_webui_service"`
	ProxyContainer   string     `json:"proxy_container"`
	PostgresName     string     `json:"postgres_container"`
	PostgresAlias    string     `json:"postgres_alias"`
	OpenWebUINetwork string     `json:"open_webui_network"`
	OpenWebUIAlias   string     `json:"open_webui_postgres_alias"`
	KamalNetwork     string     `json:"kamal_network"`
}

func pairName(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return "pair-" + a + "-" + b
}

func readManifest(t *testing.T) appNetworks {
	t.Helper()
	raw, err := os.ReadFile("../../../infra/config/app-networks.json")
	require.NoError(t, err)
	var m appNetworks
	require.NoError(t, json.Unmarshal(raw, &m))
	return m
}

func appSetOf(m appNetworks) map[string]bool {
	set := map[string]bool{}
	for _, app := range m.Apps {
		set[app] = true
	}
	return set
}

func checkManifestPairs(t *testing.T, m appNetworks) map[string]bool {
	t.Helper()
	pairs := map[string]bool{}
	for _, p := range m.Pairs {
		require.Len(t, p, 2)
		a, b := p[0], p[1]
		assert.True(t, appSetOf(m)[a], "pair app %q is unknown", a)
		assert.True(t, appSetOf(m)[b], "pair app %q is unknown", b)
		assert.Less(t, a, b, "pair must be sorted: %v", p)
		name := pairName(a, b)
		assert.False(t, pairs[name], "duplicate pair network %s", name)
		pairs[name] = true
	}
	return pairs
}

func checkManifestApps(t *testing.T, m appNetworks) {
	t.Helper()
	var keys map[string]int
	raw, err := os.ReadFile("../../../infra/config/app-keys.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &keys))
	var apps []string
	for app := range keys {
		apps = append(apps, app)
	}
	sort.Strings(apps)
	sort.Strings(m.Apps)
	assert.Equal(t, apps, m.Apps, "every app in app-keys.json has its own network")
}

func checkManifestLists(t *testing.T, m appNetworks) {
	t.Helper()
	appSet := appSetOf(m)
	for _, app := range m.PocketIDApps {
		assert.True(t, appSet[app], "pocket_id_apps has unknown app %q", app)
	}
	for _, app := range m.MetricsApps {
		assert.True(t, appSet[app], "metrics_apps has unknown app %q", app)
	}
}

var (
	condApp   = regexp.MustCompile(`^<% if app == "([a-z]+)" %>$`)
	condList  = regexp.MustCompile(`^<% if %w\[([^\]]+)\]\.include\?\(app\) %>$`)
	erbEnd    = regexp.MustCompile(`^<% end %>$`)
	addressRe = regexp.MustCompile(
		`^([A-Z][A-Z0-9_]*)_ADDRESS:\s+http://([a-z0-9-]+):\d+$`)
	keyFromRe = regexp.MustCompile(`- KEY_FROM_([A-Z]+):`)
)

type erbScope struct {
	active map[string]bool
	stack  []map[string]bool
}

func (s *erbScope) line(
	t *testing.T, line string, m appNetworks,
	hasPair func(string, string) bool,
	sourcesFor map[string]map[string]bool,
) {
	t.Helper()
	switch {
	case condApp.MatchString(line):
		s.stack = append(s.stack, s.active)
		s.active = map[string]bool{condApp.FindStringSubmatch(line)[1]: true}
	case condList.MatchString(line):
		s.stack = append(s.stack, s.active)
		s.active = map[string]bool{}
		for _, app := range strings.Fields(condList.FindStringSubmatch(line)[1]) {
			s.active[app] = true
		}
	case erbEnd.MatchString(line):
		require.NotEmpty(t, s.stack, "unbalanced ERB end")
		s.active = s.stack[len(s.stack)-1]
		s.stack = s.stack[:len(s.stack)-1]
	case addressRe.MatchString(line):
		match := addressRe.FindStringSubmatch(line)
		s.checkAddress(t, match[1], match[2], appSetOf(m), hasPair, sourcesFor)
	case keyFromRe.MatchString(line):
		match := keyFromRe.FindStringSubmatch(line)
		s.checkKeyFrom(t, match[1], m, hasPair)
	}
}

func (s *erbScope) checkAddress(
	t *testing.T, env, target string, appSet map[string]bool,
	hasPair func(string, string) bool, sourcesFor map[string]map[string]bool,
) {
	t.Helper()
	if env == "POCKET_ID" {
		for app := range s.active {
			if sourcesFor["POCKET_ID"] == nil {
				sourcesFor["POCKET_ID"] = map[string]bool{}
			}
			sourcesFor["POCKET_ID"][app] = true
		}
		return
	}
	assert.True(t, appSet[target], "%s points at unknown app %q", env, target)
	for app := range s.active {
		assert.True(t, hasPair(app, target),
			"%s on %s needs %s", env, app, pairName(app, target))
	}
}

func (s *erbScope) checkKeyFrom(
	t *testing.T, source string, m appNetworks,
	hasPair func(string, string) bool,
) {
	t.Helper()
	source = strings.ToLower(source)
	upper := strings.ToUpper(source)
	assert.True(t, appSetOf(m)[source], "KEY_FROM_%s is not an app", upper)
	for app := range s.active {
		assert.True(t, hasPair(app, source),
			"%s gets KEY_FROM_%s without %s", app, upper, pairName(app, source))
	}
}

func checkDeployAppTemplate(t *testing.T, m appNetworks, pairs map[string]bool) {
	t.Helper()
	hasPair := func(a, b string) bool { return pairs[pairName(a, b)] }
	deployRaw, err := os.ReadFile("../../../infra/config/deploy.app.yml")
	require.NoError(t, err)
	deploy := string(deployRaw)
	assert.Regexp(t, `(?m)^        - app-<%= app %>$`, deploy)

	scope := erbScope{active: appSetOf(m)} //nolint:exhaustruct // stack starts empty
	sourcesFor := map[string]map[string]bool{}
	for _, line := range strings.Split(deploy, "\n") {
		scope.line(t, strings.TrimSpace(line), m, hasPair, sourcesFor)
	}
	require.Empty(t, scope.stack, "unclosed ERB if")
	var pocketID []string
	for app := range sourcesFor["POCKET_ID"] {
		pocketID = append(pocketID, app)
	}
	sort.Strings(pocketID)
	sort.Strings(m.PocketIDApps)
	assert.Equal(t, pocketID, m.PocketIDApps)
}

func checkAccessPolicy(t *testing.T, m appNetworks, pairs map[string]bool) {
	t.Helper()
	var policy map[string]struct {
		Needs []string `json:"needs"`
	}
	raw, err := os.ReadFile("../../../common/api/access/apps.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &policy))
	appSet := appSetOf(m)
	for app, entry := range policy {
		if !appSet[app] {
			continue
		}
		for _, need := range entry.Needs {
			if appSet[need] {
				assert.True(t, pairs[pairName(app, need)], "%s needs %s in apps.json", app, need)
			}
		}
	}
}

func checkAppNetworkFiles(t *testing.T, _ appNetworks) {
	t.Helper()
	hookRaw, err := os.ReadFile("../../../.kamal/hooks/post-app-boot")
	require.NoError(t, err)
	assert.Contains(t, string(hookRaw), "scripts/kamal/app_networks.sh")
	hook, err := os.Stat("../../../.kamal/hooks/post-app-boot")
	require.NoError(t, err)
	assert.NotZero(t, hook.Mode()&0o111)
	mainTF, err := os.ReadFile("../../../infra/main.tf")
	require.NoError(t, err)
	assert.Contains(t, string(mainTF), "config/app-networks.json")
}

// The app networks come from infra/config/app-networks.json, so every app and every
// allowed call has a network and every infrastructure attachment is listed.
func TestAppNetworksManifest(t *testing.T) {
	m := readManifest(t)
	assert.Equal(t, "tools-xdoubleu-com-", m.AppServicePrefix)
	assert.Equal(t, "kamal", m.KamalNetwork)
	checkManifestApps(t, m)
	pairs := checkManifestPairs(t, m)
	checkManifestLists(t, m)
	checkDeployAppTemplate(t, m, pairs)
	checkAccessPolicy(t, m, pairs)
	checkAppNetworkFiles(t, m)
}

func TestPostgresAndPrometheusNetworks(t *testing.T) {
	m := readManifest(t)

	var postgres struct {
		Services map[string]struct {
			Networks map[string]struct {
				Aliases []string `yaml:"aliases"`
			} `yaml:"networks"`
		} `yaml:"services"`
		Networks map[string]struct {
			External bool `yaml:"external"`
		} `yaml:"networks"`
	}
	raw, err := os.ReadFile("../../../infra/postgres-compose.yml")
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(raw, &postgres))
	pg := postgres.Services["postgres"].Networks
	assert.Contains(t, pg, "kamal")
	assert.Contains(t, pg["open-webui"].Aliases, m.OpenWebUIAlias)
	for _, app := range m.Apps {
		net := "app-" + app
		require.Contains(t, pg, net, "Postgres needs %s", net)
		assert.Contains(t, pg[net].Aliases, m.PostgresAlias, "%s alias", net)
		assert.True(t, postgres.Networks[net].External, "%s external", net)
	}
	assert.True(t, postgres.Networks["open-webui"].External)

	var prometheus struct {
		Services map[string]struct {
			Networks []string `yaml:"networks"`
		} `yaml:"services"`
		Networks map[string]struct {
			External bool `yaml:"external"`
		} `yaml:"networks"`
	}
	raw, err = os.ReadFile("../../../infra/prometheus-compose.yml")
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(raw, &prometheus))
	for _, app := range m.MetricsApps {
		net := "app-" + app
		require.Contains(t, prometheus.Services["prometheus"].Networks, net)
		assert.True(t, prometheus.Networks[net].External)
	}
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
	raw, err := os.ReadFile("../../../infra/config/deploy.open-webui.yml")
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(raw, &deploy))
	assert.Equal(t, []any{"open-webui"}, deploy.Servers.Web.Options["network"])

	workflow, err := os.ReadFile("../../../.github/workflows/deploy-apps.yml")
	require.NoError(t, err)
	assert.Contains(t, string(workflow),
		"OPEN_WEBUI_DB_DSN: postgresql://open_webui:${{ secrets.OPEN_WEBUI_DB_PASSWORD }}"+
			"@open-webui-db:5432/open_webui")
}

// The gateway reads people and sessions through the sidecar's Pocket ID client,
// never with a personal API key. User bearer checks still go to Pocket ID.
func TestGatewayUsesTheSidecarForAdminReads(t *testing.T) {
	raw, err := os.ReadFile("../../../infra/services/gateway/config.yaml")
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
		"../../../infra/runtime/gateway.env",
		"../../../infra/runtime/pocket-id-proxy.env",
		"../../../infra/runtime/compose.yml",
		"../../../.kamal/secrets",
		"../../../.github/workflows/deploy-apps.yml",
		"../../../scripts/kamal/deploy_runtime.sh",
	} {
		raw, err := os.ReadFile(path)
		require.NoError(t, err, path)
		assert.NotContains(t, string(raw), "POCKET_ID_READ_KEY", path)
		assert.NotContains(t, string(raw), "CONNECTIONS_POCKET_ID_CLIENT_ID", path)
		assert.NotContains(t, string(raw), "GATEWAY_POCKET_ID_CLIENT_ID", path)
	}

	gateway, err := os.ReadFile("../../../infra/runtime/gateway.env")
	require.NoError(t, err)
	assert.Regexp(t, `(?m)^POCKET_ID_PROXY_ADDRESS=pocket-id-proxy:8080$`, string(gateway))
	assert.Regexp(t, `(?m)^POCKET_ID_ADDRESS=pocket-id:1411$`, string(gateway))

	proxy, err := os.ReadFile("../../../infra/runtime/pocket-id-proxy.env")
	require.NoError(t, err)
	assert.Regexp(t, `(?m)^POCKET_ID_CLIENT_ID=gateway-api$`, string(proxy))
	assert.Regexp(t, `(?m)^POCKET_ID_ADDRESS=http://pocket-id:1411$`, string(proxy))
	app, err := os.ReadFile("../../../infra/config/deploy.app.yml")
	require.NoError(t, err)
	assert.Regexp(t,
		`(?m)^    POCKET_ID_CLIENT_ID: connections-api$`, string(app))

	deployScript, err := os.ReadFile("../../../scripts/kamal/deploy_runtime.sh")
	require.NoError(t, err)
	assert.Contains(t, string(deployScript), "GATEWAY_POCKET_ID_CLIENT_SECRET")

	workflow, err := os.ReadFile("../../../.github/workflows/deploy-apps.yml")
	require.NoError(t, err)
	assert.Contains(t, string(workflow), "Deploy runtime stack via SSH")
	assert.Contains(t, string(workflow),
		"GATEWAY_POCKET_ID_CLIENT_SECRET: "+
			"${{ secrets.GATEWAY_POCKET_ID_CLIENT_SECRET }}")
	assert.NotContains(t, string(workflow), "GATEWAY_POCKET_ID_CLIENT_ID")
	assert.NotContains(t, string(workflow), "Deploy pocket-id-proxy via Kamal")
}

// The runtime stack joins the gateway to every app network, Pocket ID only to
// the apps that call it, and the sidecar to the kamal network only.
func TestRuntimeStackNetworks(t *testing.T) {
	m := readManifest(t)
	var compose struct {
		Services map[string]struct {
			Networks map[string]struct {
				Aliases []string `yaml:"aliases"`
			} `yaml:"networks"`
			Ports []string `yaml:"ports"`
		} `yaml:"services"`
		Networks map[string]struct {
			External bool `yaml:"external"`
		} `yaml:"networks"`
	}
	raw, err := os.ReadFile("../../../infra/runtime/compose.yml")
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(raw, &compose))

	gateway := compose.Services["gateway"]
	assert.Equal(t, []string{"0.0.0.0:443:443"}, gateway.Ports)
	assert.Contains(t, gateway.Networks, m.KamalNetwork)
	for _, app := range m.Apps {
		net := "app-" + app
		require.Contains(t, gateway.Networks, net, "gateway needs %s", net)
		assert.True(t, compose.Networks[net].External, "%s external", net)
	}
	assert.Empty(t, compose.Services["pocket-id"].Ports)
	assert.Contains(t, compose.Services["pocket-id"].Networks, m.KamalNetwork)
	for _, app := range m.PocketIDApps {
		net := "app-" + app
		require.Contains(t, compose.Services["pocket-id"].Networks, net,
			"Pocket ID needs %s", net)
		assert.Contains(t, compose.Services["pocket-id"].Networks[net].Aliases, "pocket-id")
	}
	assert.Len(t, compose.Services["pocket-id"].Networks, len(m.PocketIDApps)+1)
	assert.Empty(t, compose.Services["pocket-id-proxy"].Ports)
	assert.Contains(t, compose.Services["pocket-id-proxy"].Networks, m.KamalNetwork)
	assert.Len(t, compose.Services["pocket-id-proxy"].Networks, 1)
}
