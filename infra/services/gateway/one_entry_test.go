package gateway_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

type gwRoute struct {
	Name      string
	Hostnames []string
	Matches   []map[string]any
	Policies  map[string]any
	Backends  []struct {
		Host string
	}
}

type gwListener struct {
	Name     string
	Protocol string
	Hostname string
	TLS      struct {
		Cert string
		Key  string
	}
	Policies map[string]any
	Routes   []gwRoute
}

type gwConfig struct {
	Binds []struct {
		Port      int
		Listeners []gwListener
	}
}

// gatewayEnv reads the plain env.clear values from deploy.gateway.yml without
// evaluating its ERB.
func gatewayEnv(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("../../../config/deploy.gateway.yml")
	require.NoError(t, err)
	text := string(raw)
	start := strings.Index(text, "env:\n  clear:\n")
	require.NotEqual(t, -1, start)
	block := text[start:]
	end := strings.Index(block, "\n  secret:\n")
	require.NotEqual(t, -1, end)
	block = block[:end]
	env := map[string]string{}
	lineRe := regexp.MustCompile(`^    ([A-Z0-9_]+):\s*(.*)$`)
	for _, line := range strings.Split(block, "\n") {
		match := lineRe.FindStringSubmatch(line)
		if match == nil || strings.Contains(match[2], "<%") {
			continue
		}
		env[match[1]] = strings.Trim(match[2], `"'`)
	}
	return env
}

func expand(env map[string]string, value string) string {
	for name, replacement := range env {
		value = strings.ReplaceAll(value, "${"+name+"}", replacement)
	}
	return value
}

func gatewayConfig(t *testing.T) (gwConfig, map[string]string) {
	t.Helper()
	env := gatewayEnv(t)
	raw, err := os.ReadFile("config.yaml")
	require.NoError(t, err)
	text := expand(env, string(raw))
	var cfg gwConfig
	require.NoError(t, yaml.Unmarshal([]byte(text), &cfg))
	return cfg, env
}

func routeByName(t *testing.T, cfg gwConfig, port int, name string) gwRoute {
	t.Helper()
	for _, bind := range cfg.Binds {
		if bind.Port != port {
			continue
		}
		for _, listener := range bind.Listeners {
			for _, route := range listener.Routes {
				if route.Name == name {
					return route
				}
			}
		}
	}
	require.Failf(t, "missing route", "%s on port %d", name, port)
	return gwRoute{} //nolint:exhaustruct // only reached after Failf
}

// Every hostname terminates TLS at the gateway; only the public port has TLS,
// and the internal second step is the only other bind.
func TestGatewayTerminatesPublicTLS(t *testing.T) {
	cfg, env := gatewayConfig(t)
	require.Len(t, cfg.Binds, 2)
	var public, internal *struct {
		Port      int
		Listeners []gwListener
	}
	for i := range cfg.Binds {
		switch cfg.Binds[i].Port {
		case 443:
			public = &cfg.Binds[i]
		case 3001:
			internal = &cfg.Binds[i]
		}
	}
	require.NotNil(t, public, "public bind on 443")
	require.NotNil(t, internal, "internal second step on 3001")
	for _, listener := range public.Listeners {
		assert.Equal(t, "HTTPS", listener.Protocol, listener.Name)
		assert.Equal(t, "/tmp/agentgateway/cert.pem", listener.TLS.Cert, listener.Name)
		assert.Equal(t, "/tmp/agentgateway/key.pem", listener.TLS.Key, listener.Name)
	}
	for _, listener := range internal.Listeners {
		assert.Empty(t, listener.TLS.Cert, listener.Name)
	}

	hosts := map[string]bool{}
	listeners := map[string]gwListener{}
	for _, listener := range public.Listeners {
		listeners[listener.Name] = listener
		if listener.Hostname != "" {
			hosts[listener.Hostname] = true
		}
		for _, route := range listener.Routes {
			for _, host := range route.Hostnames {
				hosts[host] = true
			}
		}
	}
	want := []string{
		"polls.xdoubleu.com", "trains.xdoubleu.com", "todos.xdoubleu.com",
		"family.xdoubleu.com", "connections.xdoubleu.com", "games.xdoubleu.com",
		"movies.xdoubleu.com", "food.xdoubleu.com", "feeds.xdoubleu.com",
		"books.xdoubleu.com", "alerts.xdoubleu.com", "learningpaths.xdoubleu.com",
		"taste.xdoubleu.com", "mcp.xdoubleu.com",
		"id.xdoubleu.com", "ai.xdoubleu.com", "tools.xdoubleu.com",
	}
	for _, host := range want {
		assert.True(t, hosts[host], "gateway routes %s", host)
	}
	assert.Equal(t, env["POCKET_ID_HOST"], "id.xdoubleu.com")
	assert.Equal(t, env["OPEN_WEBUI_HOST"], "ai.xdoubleu.com")
	assert.Equal(t, env["LEGACY_TOOLS_HOST"], "tools.xdoubleu.com")
	assert.Equal(t, env["KAMAL_PROXY_ADDRESS"], "kamal-proxy:80")

	// Apps still ask the gateway to sign people in, and their second step checks
	// the per-app key and rights.
	for _, app := range []string{
		"polls", "trains", "todos", "family", "connections", "games", "movies",
		"food", "feeds", "books", "alerts", "learningpaths", "taste",
	} {
		first := routeByName(t, cfg, 443, app)
		assert.Contains(t, first.Policies, "oidc", app)
		second := routeByName(t, cfg, 3001, app)
		assert.Contains(t, second.Policies, "authorization", app)
		assert.Contains(t, second.Policies, "extAuthz", app)
	}
	mcp := listeners["mcp"]
	require.NotEmpty(t, mcp.Routes)
	assert.Contains(t, mcp.Routes[0].Policies, "mcpAuthentication")
	assert.Contains(t, mcp.Routes[0].Policies, "extAuthz")
}

// Public pass-throughs do not create gateway sessions and reach the apps through
// the internal proxy by hostname.
func TestPublicPassThroughRoutes(t *testing.T) {
	cfg, env := gatewayConfig(t)
	for routeName, hostKey := range map[string]string{
		"pocket-id-public":    "POCKET_ID_HOST",
		"open-webui-public":   "OPEN_WEBUI_HOST",
		"legacy-tools-public": "LEGACY_TOOLS_HOST",
	} {
		route := routeByName(t, cfg, 443, routeName)
		assert.Equal(t, []string{env[hostKey]}, route.Hostnames, routeName)
		assert.NotContains(t, route.Policies, "oidc", routeName)
		assert.NotContains(t, route.Policies, "extAuthz", routeName)
		require.Len(t, route.Backends, 1, routeName)
		assert.Equal(t, env["KAMAL_PROXY_ADDRESS"], route.Backends[0].Host, routeName)
		rewrite, ok := route.Policies["urlRewrite"].(map[string]any)
		require.True(t, ok, routeName)
		authority, ok := rewrite["authority"].(map[string]any)
		require.True(t, ok, routeName)
		assert.Equal(t, env[hostKey], authority["full"], routeName)
		transform, ok := route.Policies["transformations"].(map[string]any)
		require.True(t, ok, routeName)
		request, ok := transform["request"].(map[string]any)
		require.True(t, ok, routeName)
		removed, ok := request["remove"].([]any)
		require.True(t, ok, routeName)
		headers := []string{"x-user-id", "x-user-groups", "x-user-email", "x-gateway-key"}
		for _, header := range headers {
			assert.Contains(t, removed, header, routeName)
		}
	}
	ai := routeByName(t, cfg, 443, "open-webui-public")
	timeout, ok := ai.Policies["timeout"].(map[string]any)
	require.True(t, ok, "Open WebUI timeout")
	assert.Equal(t, "300s", timeout["requestTimeout"])
	assert.Equal(t, "300s", timeout["responseIdleTimeout"])

	// App traffic is picked by the internal proxy by hostname too.
	for _, app := range []string{"polls", "family", "books"} {
		for _, route := range []gwRoute{
			routeByName(t, cfg, 443, app),
		} {
			require.Len(t, route.Backends, 1, app)
			assert.Equal(t, "127.0.0.1:3001", route.Backends[0].Host, app)
		}
	}
}

// Only agentgateway publishes a public port. kamal-proxy is internal: its run
// config never publishes, and its TLS certificates are gone.
func TestKamalProxyIsInternal(t *testing.T) {
	for _, file := range []string{
		"config/deploy.api.yml", "config/deploy.pocket-id.yml",
		"config/deploy.open-webui.yml", "config/deploy.app.yml",
	} {
		raw, err := os.ReadFile("../../../" + file)
		require.NoError(t, err, file)
		text := string(raw)
		assert.NotContains(t, text, "\n  ssl:\n", file)
		assert.Regexp(t, `(?m)^  run:\n    publish: false$`, text, file)
		assert.Regexp(t, `(?m)^proxy:\n`, text, file)
		assert.Contains(t, text, "forward_headers: true", file)
	}

	raw, err := os.ReadFile("../../../config/deploy.gateway.yml")
	require.NoError(t, err)
	gateway := string(raw)
	assert.Regexp(t, `(?m)^    proxy: false$`, gateway)
	assert.Regexp(t, `(?m)^      publish: "0\.0\.0\.0:443:443"$`, gateway)
	assert.NotRegexp(t, `(?m)^proxy:\n`, gateway)
	assert.Contains(t, gateway, "    - ORIGIN_CERT_PEM\n")
	assert.Contains(t, gateway, "    - ORIGIN_KEY_PEM\n")

	appRaw, err := os.ReadFile("../../../config/deploy.app.yml")
	require.NoError(t, err)
	app := string(appRaw)
	assert.NotRegexp(t, `(?m)^    proxy: false$`, app)
	assert.Regexp(t, `(?m)^  host: <%= app %>\.xdoubleu\.com$`, app)
	assert.Regexp(t, `(?m)^  app_port: 8000$`, app)
	assert.Regexp(t, `(?m)^    path: /healthz$`, app)

	apiRaw, err := os.ReadFile("../../../config/deploy.api.yml")
	require.NoError(t, err)
	assert.Regexp(t, `(?m)^  host: tools\.xdoubleu\.com$`, string(apiRaw))

	dockerfile, err := os.ReadFile("Dockerfile")
	require.NoError(t, err)
	assert.Contains(t, string(dockerfile), "HEALTHCHECK")
	// Check agentgateway's plain HTTP readiness listener: the public 443 bind has
	// two TLS listeners (apps and mcp), so a no-SNI HTTPS probe to 127.0.0.1
	// cannot complete a TLS handshake and Docker would never see it healthy.
	assert.NotContains(t, string(dockerfile), "https://127.0.0.1/healthz")
	assert.Contains(t, string(dockerfile), "http://127.0.0.1:15021/healthz/ready")
	assert.Contains(t, string(dockerfile), "EXPOSE 443")
	assert.Contains(t, string(dockerfile), "ENTRYPOINT")

	entrypoint, err := os.ReadFile("entrypoint.sh")
	require.NoError(t, err)
	assert.Contains(t, string(entrypoint), "ORIGIN_CERT_PEM")
	assert.Contains(t, string(entrypoint), "ORIGIN_KEY_PEM")
	assert.Contains(t, string(entrypoint), "/config.yaml")
	assert.Contains(t, string(entrypoint), "printf '%b")

	cutover, err := os.ReadFile("../../../scripts/cutover_gateway.sh")
	require.NoError(t, err)
	assert.Contains(t, string(cutover), "kamal proxy reboot")
	assert.Contains(t, string(cutover), "attach-proxy")
}

// Every OIDC app and MCP validates tokens as the public issuer, but fetches keys
// and exchanges codes with Pocket ID internally, so startup never waits for the
// gateway's own public id.xdoubleu.com route.
func TestOIDCAndMCPSkipPublicIssuerAtStartup(t *testing.T) {
	cfg, env := gatewayConfig(t)
	assert.Equal(t, "https://id.xdoubleu.com", env["POCKET_ID_URL"])
	assert.Equal(t, "pocket-id:1411", env["POCKET_ID_ADDRESS"])
	internal := "http://" + env["POCKET_ID_ADDRESS"]
	apps := 0
	for _, bind := range cfg.Binds {
		if bind.Port != 443 {
			continue
		}
		for _, listener := range bind.Listeners {
			for _, route := range listener.Routes {
				oidc, ok := route.Policies["oidc"].(map[string]any)
				if !ok {
					continue
				}
				apps++
				assert.Equal(t, env["POCKET_ID_URL"], oidc["issuer"], route.Name)
				assert.Equal(t, env["POCKET_ID_URL"]+"/authorize",
					oidc["authorizationEndpoint"], route.Name)
				assert.Equal(t, internal+"/api/oidc/token",
					oidc["tokenEndpoint"], route.Name)
				jwks, ok := oidc["jwks"].(map[string]any)
				require.True(t, ok, route.Name)
				assert.Equal(t, internal+"/.well-known/jwks.json", jwks["url"], route.Name)
				assert.NotContains(t, oidc, "discovery", route.Name)
			}
			if listener.Name == "mcp" {
				for _, route := range listener.Routes {
					auth, ok := route.Policies["mcpAuthentication"].(map[string]any)
					require.True(t, ok, route.Name)
					assert.Equal(t, env["POCKET_ID_URL"], auth["issuer"], route.Name)
					jwks, ok := auth["jwks"].(map[string]any)
					require.True(t, ok, route.Name)
					assert.Equal(t, internal+"/.well-known/jwks.json",
						jwks["url"], route.Name)
				}
			}
		}
	}
	assert.Equal(t, 13, apps)
}
