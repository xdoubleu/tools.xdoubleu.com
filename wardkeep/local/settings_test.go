package local_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/runner"
	"tools.xdoubleu.com/wardkeep/sqlite"
)

type settingsEnv struct {
	srv     *httptest.Server
	secrets memSecrets
	path    string
}

func newSettingsEnv(t *testing.T) *settingsEnv {
	t.Helper()
	store, err := sqlite.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	env := &settingsEnv{
		srv: nil, secrets: memSecrets{}, path: filepath.Join(t.TempDir(), "c.json"),
	}
	settings := local.NewSettings(emptyConfig(), env.path, env.secrets,
		func(string) error { return nil })
	env.srv = httptest.NewServer(local.NewHandler(local.HandlerDeps{
		Svc:    local.NewServices(store, nil),
		UI:     fstest.MapFS{"index.html": {Data: []byte("x")}},
		Logger: slog.New(slog.DiscardHandler), Settings: settings,
	}))
	t.Cleanup(env.srv.Close)
	return env
}

func (e *settingsEnv) do(
	t *testing.T, method, path, body string, fromBoard bool,
) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, e.srv.URL+path,
		strings.NewReader(body))
	require.NoError(t, err)
	if fromBoard {
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	out, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return res.StatusCode, string(out)
}

func TestSettingsPageAndAPIAreForTheBoardOnly(t *testing.T) {
	env := newSettingsEnv(t)

	code, page := env.do(t, http.MethodGet, "/settings", "", false)
	assert.Equal(t, http.StatusOK, code)
	assert.Contains(t, page, "Provider keys")

	for _, call := range [][3]string{
		{http.MethodGet, "/settings/api", ""},
		{http.MethodPut, "/settings/api/secrets/claude", `{"value":"k"}`},
		{http.MethodPost, "/settings/api/mcp", `{"name":"a","url":"https://x.example"}`},
		{http.MethodPost, "/settings/api/mcp/a/login", ""},
	} {
		code, _ = env.do(t, call[0], call[1], call[2], false)
		assert.Equal(t, http.StatusForbidden, code, call[1])
	}
	assert.Empty(t, env.secrets)
}

func TestSettingsKeysNeverComeBack(t *testing.T) {
	env := newSettingsEnv(t)

	code, _ := env.do(t, http.MethodPut, "/settings/api/secrets/claude",
		`{"value":"sk-secret"}`, true)
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, "sk-secret", env.secrets["claude"])

	_, body := env.do(t, http.MethodGet, "/settings/api", "", true)
	assert.NotContains(t, body, "sk-secret")
	var st struct {
		Secrets []struct {
			Name string `json:"name"`
			Set  bool   `json:"set"`
		} `json:"secrets"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &st))
	require.Len(t, st.Secrets, 2)
	assert.True(t, st.Secrets[0].Set)
	assert.False(t, st.Secrets[1].Set)

	code, _ = env.do(t, http.MethodPut, "/settings/api/secrets/runner-token",
		`{"value":"x"}`, true)
	assert.Equal(t, http.StatusBadRequest, code)
	code, _ = env.do(t, http.MethodPut, "/settings/api/secrets/claude",
		`{"value":""}`, true)
	assert.Equal(t, http.StatusBadRequest, code)
	code, _ = env.do(t, http.MethodPut, "/settings/api/secrets/claude", `nope`, true)
	assert.Equal(t, http.StatusBadRequest, code)

	code, _ = env.do(t, http.MethodDelete, "/settings/api/secrets/claude", "", true)
	require.Equal(t, http.StatusOK, code)
	assert.Empty(t, env.secrets)
	code, _ = env.do(t, http.MethodDelete, "/settings/api/secrets/other", "", true)
	assert.Equal(t, http.StatusBadRequest, code)
}

func TestSettingsMCPServersAreKeptInTheOneConfig(t *testing.T) {
	env := newSettingsEnv(t)

	for _, bad := range []string{
		`{"name":"Bad Name","url":"https://x.example"}`,
		`{"name":"tools-apps","url":"https://x.example"}`,
		`{"name":"a","url":"http://x.example"}`,
		`{"name":"a","url":"https://"}`,
		`nope`,
	} {
		code, _ := env.do(t, http.MethodPost, "/settings/api/mcp", bad, true)
		assert.Equal(t, http.StatusBadRequest, code, bad)
	}

	code, _ := env.do(t, http.MethodPost, "/settings/api/mcp",
		`{"name":"posthog","url":"https://mcp.example/ph","jobs":true}`, true)
	require.Equal(t, http.StatusOK, code)
	code, _ = env.do(t, http.MethodPost, "/settings/api/mcp",
		`{"name":"local","url":"http://127.0.0.1:9/mcp"}`, true)
	require.Equal(t, http.StatusOK, code)
	// Adding a name again replaces it.
	code, _ = env.do(t, http.MethodPost, "/settings/api/mcp",
		`{"name":"posthog","url":"https://mcp.example/ph2","jobs":true}`, true)
	require.Equal(t, http.StatusOK, code)

	cfg, err := local.LoadConfig(env.path)
	require.NoError(t, err)
	assert.Equal(t, []local.MCPServer{
		{Name: "local", URL: "http://127.0.0.1:9/mcp", Jobs: false},
		{Name: "posthog", URL: "https://mcp.example/ph2", Jobs: true},
	}, cfg.MCP)

	_, body := env.do(t, http.MethodGet, "/settings/api", "", true)
	assert.Contains(t, body, `"signedIn":false`)

	env.secrets["mcp-posthog"] = `{"refresh_token":"r"}`
	_, body = env.do(t, http.MethodGet, "/settings/api", "", true)
	assert.Contains(t, body, `"signedIn":true`)

	code, _ = env.do(t, http.MethodPost, "/settings/api/mcp/posthog/logout", "", true)
	require.Equal(t, http.StatusOK, code)
	assert.NotContains(t, env.secrets, "mcp-posthog")

	env.secrets["mcp-posthog"] = `{"refresh_token":"r"}`
	code, _ = env.do(t, http.MethodDelete, "/settings/api/mcp/posthog", "", true)
	require.Equal(t, http.StatusOK, code)
	assert.NotContains(t, env.secrets, "mcp-posthog")
	code, _ = env.do(t, http.MethodDelete, "/settings/api/mcp/posthog", "", true)
	assert.Equal(t, http.StatusBadRequest, code)

	code, _ = env.do(t, http.MethodPost, "/settings/api/mcp/ghost/login", "", true)
	assert.Equal(t, http.StatusBadRequest, code)
}

func TestSettingsLoginFailureIsReported(t *testing.T) {
	env := newSettingsEnv(t)
	code, _ := env.do(t, http.MethodPost, "/settings/api/mcp",
		`{"name":"dead","url":"http://127.0.0.1:1/mcp"}`, true)
	require.Equal(t, http.StatusOK, code)
	code, body := env.do(t, http.MethodPost, "/settings/api/mcp/dead/login", "", true)
	assert.Equal(t, http.StatusBadRequest, code)
	assert.Contains(t, body, "error")
}

func TestJobRunnerMCPComesFromTheConfig(t *testing.T) {
	store, err := sqlite.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	cfg := emptyConfig()
	cfg.Mode = runner.ModeClaude
	cfg.MCP = []local.MCPServer{{Name: "ph", URL: "https://mcp.example/ph", Jobs: true}}
	jobs, err := local.NewJobRunner(local.NewServices(store, nil), cfg, local.JobOptions{
		Token: "t", DataDir: t.TempDir(), Secrets: memSecrets{}, Exec: noExec{},
		Log: slog.New(slog.DiscardHandler),
	})
	require.NoError(t, err)
	servers, missing, err := jobs.MCP()
	require.NoError(t, err)
	assert.Empty(t, servers)
	assert.Equal(t, []string{"ph"}, missing)
}

func emptyConfig() local.Config {
	return local.Config{
		Addr: "", DataDir: "", Server: "", Mode: "", Model: "", Image: "", MCP: nil,
		Relay: "", RelayCode: "",
		Sentry: local.SentryConfig{BaseURL: "", Org: "", Projects: nil},
	}
}

func TestJobRunnerMCPFollowsTheSettingsLive(t *testing.T) {
	store, err := sqlite.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	cfg := emptyConfig()
	cfg.Mode = runner.ModeClaude
	settings := local.NewSettings(cfg, filepath.Join(t.TempDir(), "c.json"),
		memSecrets{}, nil)
	jobs, err := local.NewJobRunner(local.NewServices(store, nil), cfg, local.JobOptions{
		Settings: settings, Token: "t", DataDir: t.TempDir(), Secrets: memSecrets{},
		Exec: noExec{}, Log: slog.New(slog.DiscardHandler),
	})
	require.NoError(t, err)
	_, missing, err := jobs.MCP()
	require.NoError(t, err)
	assert.Empty(t, missing)

	srv := httptest.NewServer(local.NewHandler(local.HandlerDeps{
		Svc:    local.NewServices(store, nil),
		UI:     fstest.MapFS{"index.html": {Data: []byte("x")}},
		Logger: slog.New(slog.DiscardHandler), Settings: settings,
	}))
	t.Cleanup(srv.Close)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		srv.URL+"/settings/api/mcp",
		strings.NewReader(`{"name":"ph","url":"https://mcp.example/ph","jobs":true}`))
	require.NoError(t, err)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	_ = res.Body.Close()

	_, missing, err = jobs.MCP()
	require.NoError(t, err)
	assert.Equal(t, []string{"ph"}, missing)
}

func TestOpenBrowserReportsAMissingOpenCommand(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	require.Error(t, local.OpenBrowser("https://example.com"))
}
