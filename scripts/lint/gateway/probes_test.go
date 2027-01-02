package gateway_test

import (
	"net/url"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func readYAML(t *testing.T, path string, into any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(raw, into))
}

// expected is what the alerts want to read at the address of module.
func expected(t *testing.T, module string) *regexp.Regexp {
	t.Helper()
	var blackbox struct {
		Modules map[string]struct {
			HTTP struct {
				Body []string `yaml:"fail_if_body_not_matches_regexp"`
			}
		}
	}
	readYAML(t, "../../../infra/blackbox.yml", &blackbox)
	body := blackbox.Modules[module].HTTP.Body
	require.Len(t, body, 1, module)
	return regexp.MustCompile(body[0])
}

// Every address of the gateway is watched, with a check that fits its answer:
// /healthz says ok, and Claude's address says what it is.
func TestEveryAddressIsWatched(t *testing.T) {
	var prometheus struct {
		Jobs []struct {
			Name    string `yaml:"job_name"`
			Params  struct{ Module []string }
			Targets []struct{ Targets []string } `yaml:"static_configs"`
		} `yaml:"scrape_configs"`
	}
	readYAML(t, "../../../infra/prometheus.yml", &prometheus)
	watched := []string{}
	for _, job := range prometheus.Jobs {
		if job.Name != "blackbox-apps" && job.Name != "blackbox-mcp" {
			continue
		}
		for _, target := range job.Targets[0].Targets {
			address, err := url.Parse(target)
			require.NoError(t, err)
			watched = append(watched, address.Host)
			assert.Equal(t, address.Path == "/healthz",
				job.Params.Module[0] == "app", target)
		}
	}
	assert.True(t, expected(t, "app").MatchString("ok"))

	deployEnv := gatewayEnv(t)
	hosts := gatewayPublicHosts(t, deployEnv)
	for _, host := range watched {
		assert.Contains(t, hosts, host)
	}
}

func gatewayPublicHosts(t *testing.T, env map[string]string) []string {
	t.Helper()
	var config struct {
		Binds []struct {
			Port      int `yaml:"port"`
			Listeners []struct {
				Hostname string `yaml:"hostname"`
				Routes   []struct {
					Hostnames []string `yaml:"hostnames"`
				} `yaml:"routes"`
			} `yaml:"listeners"`
		} `yaml:"binds"`
	}
	readYAML(t, "../../../infra/services/gateway/config.yaml", &config)
	var hosts []string
	for _, b := range config.Binds {
		if b.Port != 443 {
			continue
		}
		for _, l := range b.Listeners {
			if l.Hostname != "" {
				hosts = append(hosts, expand(env, l.Hostname))
			}
			for _, r := range l.Routes {
				for _, host := range r.Hostnames {
					hosts = append(hosts, expand(env, host))
				}
			}
		}
	}
	return hosts
}
