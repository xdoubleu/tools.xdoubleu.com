package gateway_test

import (
	"os"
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

// gatewayEnv reads the plain values from the runtime stack's gateway.env.
func gatewayEnv(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("../../../infra/runtime/gateway.env")
	require.NoError(t, err)
	env := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if ok {
			env[name] = value
		}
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
	raw, err := os.ReadFile("../../../infra/services/gateway/config.yaml")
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
	require.Len(t, public.Listeners, 1, "one TLS listener for every hostname")
	for _, listener := range public.Listeners {
		assert.Equal(t, "HTTPS", listener.Protocol, listener.Name)
		assert.Equal(t, "/tmp/agentgateway/cert.pem", listener.TLS.Cert, listener.Name)
		assert.Equal(t, "/tmp/agentgateway/key.pem", listener.TLS.Key, listener.Name)
	}
	for _, listener := range internal.Listeners {
		assert.Empty(t, listener.TLS.Cert, listener.Name)
	}

	hosts := map[string]bool{}
	for _, listener := range public.Listeners {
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
		"id.xdoubleu.com", "ai.xdoubleu.com",
	}
	for _, host := range want {
		assert.True(t, hosts[host], "gateway routes %s", host)
	}
	assert.Equal(t, env["POCKET_ID_HOST"], "id.xdoubleu.com")
	assert.Equal(t, env["OPEN_WEBUI_HOST"], "ai.xdoubleu.com")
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
	mcp := routeByName(t, cfg, 443, "mcp")
	assert.Equal(t, []string{env["MCP_HOST"]}, mcp.Hostnames)
	assert.Contains(t, mcp.Policies, "mcpAuthentication")
	assert.Contains(t, mcp.Policies, "extAuthz")
}

// Public pass-throughs do not create gateway sessions and reach the apps through
// the internal proxy by hostname.
func TestPublicPassThroughRoutes(t *testing.T) {
	cfg, env := gatewayConfig(t)
	for routeName, hostKey := range map[string]string{
		"pocket-id-public":  "POCKET_ID_HOST",
		"open-webui-public": "OPEN_WEBUI_HOST",
	} {
		route := routeByName(t, cfg, 443, routeName)
		assert.Equal(t, []string{env[hostKey]}, route.Hostnames, routeName)
		assert.NotContains(t, route.Policies, "oidc", routeName)
		assert.NotContains(t, route.Policies, "extAuthz", routeName)
		require.Len(t, route.Backends, 1, routeName)
		backend := env["KAMAL_PROXY_ADDRESS"]
		if routeName == "pocket-id-public" {
			backend = env["POCKET_ID_ADDRESS"]
		}
		assert.Equal(t, backend, route.Backends[0].Host, routeName)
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
// config never publishes, and its TLS certificates are gone. The runtime stack
// itself publishes only the gateway's 443.
func TestKamalProxyIsInternal(t *testing.T) {
	for _, file := range []string{
		"infra/config/deploy.open-webui.yml", "infra/config/deploy.app.yml",
	} {
		raw, err := os.ReadFile("../../../" + file)
		require.NoError(t, err, file)
		text := string(raw)
		assert.NotContains(t, text, "\n  ssl:\n", file)
		assert.Regexp(t, `(?m)^  run:\n    publish: false$`, text, file)
		assert.Regexp(t, `(?m)^proxy:\n`, text, file)
		assert.Contains(t, text, "forward_headers: true", file)
	}

	composeRaw, err := os.ReadFile("../../../infra/runtime/compose.yml")
	require.NoError(t, err)
	compose := string(composeRaw)
	assert.Contains(t, compose, `"0.0.0.0:443:443"`)
	assert.Contains(t, compose, "container_name: gateway")
	assert.Contains(t, compose, "container_name: pocket-id")
	assert.Contains(t, compose, "container_name: pocket-id-proxy")
	deployScript, err := os.ReadFile("../../../scripts/kamal/deploy_runtime.sh")
	require.NoError(t, err)
	assert.Contains(t, string(deployScript), "ORIGIN_CERT_PEM")
	assert.Contains(t, string(deployScript), "ORIGIN_KEY_PEM")

	appRaw, err := os.ReadFile("../../../infra/config/deploy.app.yml")
	require.NoError(t, err)
	app := string(appRaw)
	assert.NotRegexp(t, `(?m)^    proxy: false$`, app)
	assert.Regexp(t, `(?m)^  host: <%= app %>\.xdoubleu\.com$`, app)
	assert.Regexp(t, `(?m)^  app_port: 8000$`, app)
	assert.Regexp(t, `(?m)^    path: /healthz$`, app)

	dockerfile, err := os.ReadFile("../../../infra/services/gateway/Dockerfile")
	require.NoError(t, err)
	assert.Contains(t, string(dockerfile), "HEALTHCHECK")
	// Check agentgateway's plain HTTP readiness listener: the public 443 bind has
	// two TLS listeners (apps and mcp), so a no-SNI HTTPS probe to 127.0.0.1
	// cannot complete a TLS handshake and Docker would never see it healthy.
	assert.NotContains(t, string(dockerfile), "https://127.0.0.1/healthz")
	assert.Contains(t, string(dockerfile), "http://127.0.0.1:15021/healthz/ready")
	assert.Contains(t, string(dockerfile), "EXPOSE 443")
	assert.Contains(t, string(dockerfile), "ENTRYPOINT")

	entrypoint, err := os.ReadFile("../../../infra/services/gateway/entrypoint.sh")
	require.NoError(t, err)
	assert.Contains(t, string(entrypoint), "ORIGIN_CERT_PEM")
	assert.Contains(t, string(entrypoint), "ORIGIN_KEY_PEM")
	assert.Contains(t, string(entrypoint), "/config.yaml")
	assert.Contains(t, string(entrypoint), "printf '%b")

	cutover, err := os.ReadFile("../../../scripts/kamal/cutover_gateway.sh")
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
				if auth, ok := route.Policies["mcpAuthentication"].(map[string]any); ok {
					assert.Equal(t, env["POCKET_ID_URL"], auth["issuer"], route.Name)
					jwks, hasJWKS := auth["jwks"].(map[string]any)
					require.True(t, hasJWKS, route.Name)
					assert.Equal(t, internal+"/.well-known/jwks.json",
						jwks["url"], route.Name)
				}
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
		}
	}
	assert.Equal(t, 13, apps)
}
