package gateway_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

type route struct {
	Name    string
	Matches []struct {
		Path map[string]string
	}
	Policies map[string]any
}

// Whoever adds a page that needs no account has to add it here too.
func TestWhatNeedsNoAccount(t *testing.T) {
	raw, err := os.ReadFile("config.yaml")
	require.NoError(t, err)
	var config struct {
		Binds []struct {
			Port      int
			Listeners []struct{ Routes []route }
		}
	}
	require.NoError(t, yaml.Unmarshal(raw, &config))
	require.Equal(t, 3000, config.Binds[0].Port)

	public := map[string][]string{}
	var routes []route
	for _, listener := range config.Binds[0].Listeners {
		routes = append(routes, listener.Routes...)
	}
	for _, r := range routes {
		_, person := r.Policies["oidc"]
		_, program := r.Policies["mcpAuthentication"]
		if program {
			assert.Contains(t, r.Policies, "extAuthz", r.Name)
			assert.Contains(t, r.Policies, "authorization", r.Name)
		}
		if person || program {
			continue
		}
		for _, match := range r.Matches {
			for kind, path := range match.Path {
				public[r.Name] = append(public[r.Name], kind+" "+path)
			}
		}
	}
	assert.Equal(t, map[string][]string{
		"health": {"exact /healthz"},
		"polls-public": {
			"pathPrefix /vote",
			"pathPrefix /polls/vote",
			"pathPrefix /page-assets",
			"exact /icon.svg",
			"exact /healthz",
			"exact /theme-init.js",
			"exact /time-zone.js",
		},
	}, public)
}
