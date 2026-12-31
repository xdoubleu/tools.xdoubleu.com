package gateway_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"tools.xdoubleu.com/platform/api/access"
)

type route struct {
	Name    string
	Matches []struct {
		Path map[string]string
	}
	Policies map[string]any
}

type listener struct {
	Name     string
	Hostname string
	Policies map[string]any
	Routes   []route
}

type bind struct {
	Port      int
	Listeners []listener
}

func binds(t *testing.T) []bind {
	t.Helper()
	raw, err := os.ReadFile("config.yaml")
	require.NoError(t, err)
	var config struct{ Binds []bind }
	require.NoError(t, yaml.Unmarshal(raw, &config))
	require.Len(t, config.Binds, 2)
	require.Equal(t, 443, config.Binds[0].Port)
	require.Equal(t, 3001, config.Binds[1].Port)
	return config.Binds
}

// Whoever signed out in Pocket ID is sent back to step 1 without the cookie from
// there, or they would go round in circles. The gateway makes its name from the
// names of the route.
func TestEveryAppForgetsItsOwnSession(t *testing.T) {
	config := binds(t)
	first, second := config[0].Listeners[0], config[1].Listeners
	apps := 0
	for _, r := range first.Routes {
		if _, asks := r.Policies["oidc"]; !asks {
			continue
		}
		require.Less(t, apps, len(second), r.Name)
		app := second[apps]
		apps++
		assert.Equal(t, r.Name, app.Name)
		assert.Contains(t, app.Policies, "authorization", r.Name)
		assert.Contains(t, app.Policies, "extAuthz", r.Name)

		key := sha256.Sum256([]byte("route/default/default/bind/443/" +
			first.Name + "/default/" + r.Name))
		last := app.Routes[len(app.Routes)-1]
		answer, ok := last.Policies["directResponse"].(map[string]any)
		require.True(t, ok, r.Name)
		headers, ok := answer["headers"].(map[string]any)
		require.True(t, ok, r.Name)
		assert.Contains(t, headers["set-cookie"],
			"agw_oidc_s_"+hex.EncodeToString(key[:8])+"=;", r.Name)
	}
	assert.Len(t, second, apps)
}

// Renewing a session needs a refresh token that Pocket ID lets outlive its own
// session, which it only does when the app asks for offline_access.
func TestEveryAppCanRenewItsSession(t *testing.T) {
	config := binds(t)
	apps := 0
	for _, r := range config[0].Listeners[0].Routes {
		oidc, ok := r.Policies["oidc"].(map[string]any)
		if !ok {
			continue
		}
		apps++
		assert.Contains(t, oidc["scopes"], "offline_access", r.Name)
	}
	assert.Equal(t, len(config[1].Listeners), apps)
}

// Whoever adds a page that needs no account has to add it here too.
func TestWhatNeedsNoAccount(t *testing.T) {
	public := map[string][]string{}
	var routes []route
	for _, each := range binds(t)[0].Listeners {
		routes = append(routes, each.Routes...)
	}
	for _, r := range routes {
		_, person := r.Policies["oidc"]
		_, program := r.Policies["mcpAuthentication"]
		_, device := r.Policies["extAuthz"]
		if program || device {
			assert.Contains(t, r.Policies, "extAuthz", r.Name)
			assert.Contains(t, r.Policies, "authorization", r.Name)
		}
		if person || program || device {
			continue
		}
		for _, match := range r.Matches {
			for kind, path := range match.Path {
				public[r.Name] = append(public[r.Name], kind+" "+path)
			}
		}
	}
	assert.Equal(t, map[string][]string{
		"health":              {"exact /healthz"},
		"pocket-id-public":    {"pathPrefix /"},
		"open-webui-public":   {"pathPrefix /"},
		"legacy-tools-public": {"pathPrefix /"},
		"polls-public": {
			"pathPrefix /vote",
			"pathPrefix /polls/vote",
			"pathPrefix /page-assets",
			"exact /icon.svg",
			"exact /healthz",
			"exact /theme-init.js",
			"exact /time-zone.js",
		},
		"trains-public":      {"exact /icon.svg", "exact /healthz"},
		"todos-public":       {"exact /icon.svg", "exact /healthz"},
		"todos-board-hooks":  {"pathPrefix /board-hooks/"},
		"family-public":      {"exact /icon.svg", "exact /healthz"},
		"connections-public": {"exact /icon.svg", "exact /healthz"},
		"games-public":       {"exact /icon.svg", "exact /healthz"},
		"movies-public":      {"exact /icon.svg", "exact /healthz"},
		"food-public": {
			"exact /icon.svg", "exact /healthz",
		},
		"feeds-public": {
			"exact /email/inbound", "exact /icon.svg", "exact /healthz",
		},
		"books-public": {
			"exact /icon.svg", "exact /healthz",
		},
		"alerts-public": {
			"exact /icon.svg", "exact /healthz",
		},
		"learningpaths-public": {
			"exact /icon.svg", "exact /healthz",
		},
		"taste-public": {
			"exact /icon.svg", "exact /healthz",
		},
	}, public)
}

// A device key is checked at Pocket ID's userinfo address, and the app only
// learns who the person is once Pocket ID says they are still in the app's group.
func TestDeviceKeysUsePocketID(t *testing.T) {
	routes := map[string]*route{}
	for _, each := range binds(t)[0].Listeners {
		for i := range each.Routes {
			routes[each.Routes[i].Name] = &each.Routes[i]
		}
	}
	for name, want := range map[string]struct {
		path  map[string]string
		group string
		part  string
	}{
		"food-calendar": {
			path:  map[string]string{"pathPrefix": "/mealplans/ical/"},
			group: "food", part: `request.path.split("/")[3]`,
		},
		"books-kobo": {
			path:  map[string]string{"pathPrefix": "/books/kobo/"},
			group: "books", part: `request.path.split("/")[3]`,
		},
		"books-kobo-gateway": {
			path:  map[string]string{"pathPrefix": "/downloads/kobo-gateway/"},
			group: "books", part: `request.headers["authorization"]`,
		},
		"alerts-ingest": {
			path:  map[string]string{"pathPrefix": "/ingest/"},
			group: "alerts", part: `request.path.split("/")[2]`,
		},
		"todos-hooks": {
			path:  map[string]string{"pathPrefix": "/webhooks/"},
			group: "todos", part: `request.path.split("/")[2]`,
		},
	} {
		found := routes[name]
		require.NotNil(t, found, name)
		assert.Equal(t, want.path, found.Matches[0].Path, name)
		ext, ok := found.Policies["extAuthz"].(map[string]any)
		require.True(t, ok, name)
		protocol, ok := ext["protocol"].(map[string]any)
		require.True(t, ok, name)
		http, ok := protocol["http"].(map[string]any)
		require.True(t, ok, name)
		assert.Equal(t, `"/api/oidc/userinfo"`, http["path"], name)
		headers, ok := http["addRequestHeaders"].(map[string]any)
		require.True(t, ok, name)
		assert.Contains(t, headers["authorization"], want.part, name)
		assert.Equal(t,
			map[string]any{"key": []any{want.part}, "ttl": "5s"},
			ext["cache"], name)
		assert.Equal(t,
			map[string]any{"rules": []any{`"` + want.group + `" in extauthz.groups`}},
			found.Policies["authorization"], name)
	}
}

// Each app asks for its own groups, as apps.json has them, on every page that isn't
// public. So being kept out needs no check by hand per app.
func TestEveryAppAsksForItsOwnGroups(t *testing.T) {
	for _, app := range binds(t)[1].Listeners {
		var may []string
		of := access.Of(app.Name)
		groups := append([]string{of.Users}, of.Through...)
		for _, other := range append([]string{app.Name}, access.NeededBy(app.Name)...) {
			groups = append(groups, access.Of(other).Admins)
		}
		seen := map[string]bool{"": true}
		for _, group := range groups {
			if !seen[group] {
				may = append(may, `"`+group+`" in extauthz.groups`)
			}
			seen[group] = true
		}
		require.NotEmpty(t, may, app.Name)
		for _, r := range app.Routes {
			if _, signsOut := r.Policies["directResponse"]; signsOut {
				continue
			}
			assert.Contains(t, r.Policies, "extAuthz", app.Name)
			assert.Equal(t,
				map[string]any{"rules": []any{strings.Join(may, " || ")}},
				r.Policies["authorization"], app.Name)
		}
	}
}
