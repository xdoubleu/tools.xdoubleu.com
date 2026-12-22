package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
	"tools.xdoubleu.com/factory-runner/internal/runner"
	"tools.xdoubleu.com/wardcase/vm"
)

// memSecrets is an in-memory SecretStore.
type memSecrets struct {
	values map[string]string
	setErr error
}

func newMemSecrets() *memSecrets {
	return &memSecrets{values: map[string]string{}, setErr: nil}
}

func (m *memSecrets) GetSecret(name string) (string, error) {
	if v, ok := m.values[name]; ok {
		return v, nil
	}
	return "", runner.ErrNoSecret
}

func (m *memSecrets) SetSecret(name, value string) error {
	if m.setErr != nil {
		return m.setErr
	}
	if value == "" {
		return errors.New("a secret is one non-empty line")
	}
	m.values[name] = value
	return nil
}

// claimedJob is a job with only its board account filled in.
func claimedJob(clientID, secret string) *runner.ClaimedJob {
	return &runner.ClaimedJob{
		Routine: "", ChatID: "", LocalBranch: false,
		Review: &jobloop.ReviewDecision{HumanReview: false, Reviewer: ""},
		RepoID: "",
		ID:     "", TaskID: "", RepoOwner: "", RepoName: "", DefaultBranch: "",
		Prompt: "", Branch: "", TimeLimitMinutes: 0,
		MCPClientID: clientID, MCPClientSecret: secret, ResumeSessionID: "",
	}
}

func withSecretInput(e env, input string) (env, *memSecrets) {
	secrets := newMemSecrets()
	e.app.secrets = secrets
	e.app.stdin = strings.NewReader(input)
	return e, secrets
}

func TestAConfiguredSecretIsReadFromStdinAndNeverEchoed(t *testing.T) {
	e, secrets := withSecretInput(newEnv(t), "  sk-ant-oat01-the-token\n")

	require.Equal(t, 0, e.do("config", "secret", "claude"))

	assert.Equal(t, "sk-ant-oat01-the-token", secrets.values["claude"])
	assert.Contains(t, e.out.String(), "Stored the claude secret")
	assert.NotContains(t, e.out.String(), "sk-ant")
	assert.NotContains(t, e.errs.String(), "sk-ant")
}

func TestASecretThatCannotBeStoredIsRefusedWithoutEchoingIt(t *testing.T) {
	for name, tc := range map[string]struct {
		args  []string
		input string
		store error
		want  string
	}{
		"empty": {
			[]string{"config", "secret", "claude"}, "  \n", nil, "non-empty",
		},
		"too long": {
			[]string{"config", "secret", "openrouter"}, strings.Repeat("a", 5000), nil,
			"longer than",
		},
		"keychain": {
			[]string{"config", "secret", "claude"}, "s3cr3t-value",
			errors.New("keychain locked"), "keychain locked",
		},
		"no name": {[]string{"config", "secret"}, "x", nil, "usage"},
		"extra":   {[]string{"config", "secret", "claude", "x"}, "x", nil, "usage"},
	} {
		e, secrets := withSecretInput(newEnv(t), tc.input)
		secrets.setErr = tc.store

		assert.Equal(t, 1, e.do(tc.args...), name)
		assert.Contains(t, e.errs.String(), tc.want, name)
		assert.NotContains(t, e.errs.String(), "s3cr3t-value", name)
		assert.Empty(t, secrets.values, name)
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errors.New("stdin closed") }

func TestAnUnreadableStdinIsAnError(t *testing.T) {
	e, _ := withSecretInput(newEnv(t), "")
	e.app.stdin = brokenReader{}
	assert.Equal(t, 1, e.do("config", "secret", "claude"))
	assert.Contains(t, e.errs.String(), "stdin closed")
}

func TestTheCommitAuthorAddressIsConfigurable(t *testing.T) {
	e, _ := withSecretInput(newEnv(t), "")
	require.Equal(t, 0, e.do("config", "show"))
	assert.Contains(t, e.out.String(), "bot-email: "+runner.DefaultBotEmail+"\n")

	const bot = "123+factory[bot]@users.noreply.github.com"
	require.Equal(t, 0, e.do("config", "bot-email", bot))
	e.out.Reset()
	require.Equal(t, 0, e.do("config", "show"))
	assert.Contains(t, e.out.String(), "bot-email: "+bot)

	for _, bad := range []string{"", "no-at-sign", "a b@c.d", "a@b\nc", "<x@y.z>"} {
		assert.Equal(t, 1, e.do("config", "bot-email", bad), bad)
	}
}

func TestTheJobRunnerReadsItsCredentialsFromTheKeychainWhenAJobNeedsThem(t *testing.T) {
	e, secrets := withSecretInput(newEnv(t), "")
	cfg := runner.Config{
		Server: "https://example.com/api", Image: "", DataDir: e.app.home + "/d",
		GoModCache: "", NPMCache: "", BotEmail: "bot@example.com",
		Mode:    "",
		MaxJobs: 0,
		OnLimit: "", FallbackModel: "",
		RoutineModel: "", RoutineURL: "", Sandbox: "container",
	}
	jr, err := newJobRunner(context.Background(), e.app, cfg, "frt_tok", quietLog(),
		versionExec{out: "container CLI version 1.6.1", err: nil})
	require.NoError(t, err)

	assert.Equal(t, "bot@example.com", jr.AuthorEmail)
	_, err = jr.ClaudeToken()
	require.ErrorIs(t, err, runner.ErrNoSecret, "nothing stored yet")
	secrets.values["claude"] = "tok-1"
	got, err := jr.ClaudeToken()
	require.NoError(t, err)
	assert.Equal(t, "tok-1", got, "read at job time, not at startup")

	job := claimedJob("agent-1", "s")
	proxy, err := jr.Proxy(job, nil, nil)
	require.NoError(t, err)
	assert.NotNil(t, proxy)
	box, ok := jr.Sandbox.(*runner.ContainerSandbox)
	require.True(t, ok)
	assert.Equal(t, runner.EgressProxyPort, box.ProxyPort)
}

func proxyDo(h http.Handler, method, target string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, strings.NewReader("{}")))
	return rec.Code
}

func TestAJobProxyOffersTheBoardOnlyToAJobWithItsOwnAccount(t *testing.T) {
	cfg := runner.Config{
		Sandbox: "",
		Server:  "http://127.0.0.1:1", Image: "", DataDir: "",
		GoModCache: "", NPMCache: "", BotEmail: "",
		Mode:    "",
		MaxJobs: 0,
		OnLimit: "", FallbackModel: "",
		RoutineModel: "", RoutineURL: "",
	}
	secrets := newMemSecrets()
	log := quietLog()

	with, err := newJobProxy(cfg,
		claimedJob("agent-1", "s"), secrets, nil, nil, log)
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadGateway, proxyDo(with, http.MethodPost, "/mcp"),
		"the route exists; the token server is unreachable here")

	without, err := newJobProxy(cfg, claimedJob("", ""), secrets, nil, nil, log)
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, proxyDo(without, http.MethodPost, "/mcp"),
		"no account, no board")
}

func TestAJobProxyReadsTheOpenRouterKeyOnlyWhenTheRouteIsUsed(t *testing.T) {
	cfg := runner.Config{
		Sandbox: "",
		Server:  "http://127.0.0.1:1", Image: "", DataDir: "",
		GoModCache: "", NPMCache: "", BotEmail: "",
		Mode:    "",
		MaxJobs: 0,
		OnLimit: "", FallbackModel: "",
		RoutineModel: "", RoutineURL: "",
	}
	p, err := newJobProxy(cfg, claimedJob("", ""), newMemSecrets(), nil, nil, quietLog())
	require.NoError(t, err)

	assert.Equal(t, http.StatusBadGateway,
		proxyDo(p, http.MethodPost, "/provider-openrouter/v1/chat/completions"),
		"no key stored: the request fails, the job does not")
	assert.Equal(t, http.StatusForbidden, proxyDo(p, http.MethodGet, "/other"))
	_ = io.Discard
}

func TestOnlyTheProdPentestRoutineGetsTheAuditRoutes(t *testing.T) {
	cfg := runner.Config{
		Sandbox: "",
		Server:  "http://127.0.0.1:1", Image: "", DataDir: "",
		GoModCache: "", NPMCache: "", BotEmail: "",
		Mode:    "",
		MaxJobs: 0,
		OnLimit: "", FallbackModel: "",
		RoutineModel: "", RoutineURL: "",
	}
	// A POST is refused by the route's method rule before any network call.
	for routine, want := range map[string]int{
		"prod-pentest": http.StatusMethodNotAllowed,
		"":             http.StatusForbidden,
		"other":        http.StatusForbidden,
	} {
		job := claimedJob("", "")
		job.Routine = routine
		p, err := newJobProxy(cfg, job, newMemSecrets(), nil, nil, quietLog())
		require.NoError(t, err)
		assert.Equal(t, want, proxyDo(p, http.MethodPost, "/audit-govuln/x"), routine)
	}
}

func TestOnlyRoutineJobsGetTheLocalModelRoute(t *testing.T) {
	teapot := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}
	local := httptest.NewServer(http.HandlerFunc(teapot))
	t.Cleanup(local.Close)
	cfg := runner.Config{
		Sandbox: "",
		Server:  "http://127.0.0.1:1", Image: "", DataDir: "",
		GoModCache: "", NPMCache: "", BotEmail: "", Mode: "", MaxJobs: 0,
		OnLimit: "", FallbackModel: "",
		RoutineModel: "library/gpt-oss:20b", RoutineURL: local.URL,
	}
	for routine, want := range map[string]int{
		"board-hygiene": http.StatusTeapot,
		"":              http.StatusForbidden,
	} {
		job := claimedJob("", "")
		job.Routine = routine
		p, err := newJobProxy(cfg, job, newMemSecrets(), nil, nil, quietLog())
		require.NoError(t, err)
		assert.Equal(t, want,
			proxyDo(p, http.MethodPost, "/provider-local/v1/chat/completions"), routine)
	}
}

func TestTheJobRunnerUsesOpenShellByDefault(t *testing.T) {
	e := newEnv(t)
	var image string
	box := &vm.OpenShellSandbox{} //nolint:exhaustruct // only its identity matters
	prev := newOpenShell
	newOpenShell = func(img string) (*vm.OpenShellSandbox, func() error, error) {
		image = img
		return box, func() error { return nil }, nil
	}
	t.Cleanup(func() { newOpenShell = prev })
	cfg := runner.Config{ //nolint:exhaustruct // defaults
		Server: "https://example.com/api", DataDir: e.app.home + "/d",
	}
	jr, err := newJobRunner(context.Background(), e.app, cfg, "frt_tok", quietLog(), nil)
	require.NoError(t, err)
	assert.Same(t, box, jr.Sandbox)
	assert.NotEmpty(t, image)
	assert.NotNil(t, jr.SweepVMs)
}

func TestConfigSandboxIsSavedAndValidated(t *testing.T) {
	e := newEnv(t)
	require.Equal(t, 0, e.do("config", "sandbox", "container"))
	assert.Equal(t, 1, e.do("config", "sandbox", "docker"))
	cfg := runner.Config{} //nolint:exhaustruct // zero
	assert.False(t, cfg.UsesContainer())
	require.NoError(t, cfg.SetSandbox("container"))
	assert.True(t, cfg.UsesContainer())
}

// dfExec answers `colima ssh df` with the given free kilobytes and every other
// command with nothing.
type dfExec struct{ kb string }

func (d dfExec) Exec(
	_ context.Context, argv []string, _ io.Reader, out io.Writer,
) (int, error) {
	if argv[0] == "colima" {
		_, _ = io.WriteString(out, "h\n/dev/x 1 1 "+d.kb+" 1% /var/lib/docker\n")
	}
	return 0, nil
}

func TestTheJobRunnerHoldsClaimsOnALowDockerDisk(t *testing.T) {
	e := newEnv(t)
	prev := newOpenShell
	newOpenShell = func(string) (*vm.OpenShellSandbox, func() error, error) {
		box := &vm.OpenShellSandbox{} //nolint:exhaustruct // identity
		return box, func() error { return nil }, nil
	}
	t.Cleanup(func() { newOpenShell = prev })
	prevFree := diskFree
	diskFree = func(string) (uint64, error) { return 100 << 30, nil }
	t.Cleanup(func() { diskFree = prevFree })
	cfg := runner.Config{ //nolint:exhaustruct // defaults
		Server: "https://example.com/api", DataDir: e.app.home + "/d",
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	jr, err := newJobRunner(ctx, e.app, cfg, "frt_tok", quietLog(), dfExec{kb: "1024"})
	require.NoError(t, err)
	err = jr.Preflight(ctx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disk nearly full: colima:/var/lib/docker")

	jr, err = newJobRunner(ctx, e.app, cfg, "frt_tok", quietLog(),
		dfExec{kb: "99999999"})
	require.NoError(t, err)
	assert.NoError(t, jr.Preflight(ctx))
}
