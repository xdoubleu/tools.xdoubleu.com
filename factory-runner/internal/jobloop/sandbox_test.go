package jobloop_test

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAJobProxyReplacesTheSandboxsOwnAndTheEnvFileIsInAStableOrder(t *testing.T) {
	t.Parallel()
	var envBody string
	exec := newExecScript(routesAnswer)
	exec.onExec = func(argv []string, _ string) {
		for i, a := range argv {
			if a == "--env-file" {
				body, err := os.ReadFile(argv[i+1])
				require.NoError(t, err)
				envBody = string(body)
			}
		}
	}
	var sandboxGateway, jobGateway string
	box := sandboxWith(t, exec)
	box.ProxyPort = 8118
	box.Proxy = &fakeProxy{
		gateway: &sandboxGateway, err: nil, port: nil, onStop: func() {},
	}
	s := spec(t, io.Discard)
	s.Proxy = &fakeProxy{gateway: &jobGateway, err: nil, port: nil, onStop: func() {}}

	_, err := box.Run(context.Background(), s)
	require.NoError(t, err)

	assert.Equal(t, "10.231.7.1", jobGateway)
	assert.Empty(t, sandboxGateway, "the job's proxy is used, not the sandbox's")
	assert.Equal(t, strings.Join([]string{
		"GOCACHE=/session/go-build",
		"GODEBUG=netdns=go",
		"GOMODCACHE=/session/gomodcache",
		"GOPROXY=file:///opt/gomodcache/cache/download,http://10.231.7.1:8118/goproxy/",
		"GOSUMDB=off",
		"GOTOOLCHAIN=local",
		"GOVULNDB=http://10.231.7.1:8118/govuln",
		"HOME=/tmp/home", "RES_OPTIONS=timeout:1 attempts:1",
		"npm_config_cache=/tmp/npmcache",
		"npm_config_prefer_offline=true",
		"npm_config_registry=http://10.231.7.1:8118/npm/",
		"WARDCASE_GATEWAY=10.231.7.1", "WARDCASE_PROXY=http://10.231.7.1:8118",
		"SECRET=s3cret", "WARDCASE_RUN=0a1b2c3d-4e5f", "",
	}, "\n"), envBody)
}

func TestTheSandboxOwnsTheVariablesThatSayWhereItsProxyIs(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"WARDCASE_GATEWAY", "WARDCASE_PROXY"} {
		exec := newExecScript(routesAnswer)
		s := spec(t, io.Discard)
		s.Env[key] = "http://evil.example"

		_, err := sandboxWith(t, exec).Run(context.Background(), s)

		require.ErrorContains(t, err, "set by the sandbox", key)
		assert.Empty(t, exec.calls, key)
	}
}
