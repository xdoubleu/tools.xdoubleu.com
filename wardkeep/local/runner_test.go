//nolint:exhaustruct // fixtures set only the fields a case needs
package local_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/vm"
	factoryv1 "tools.xdoubleu.com/wardkeep/gen/factory/v1"
	"tools.xdoubleu.com/wardkeep/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/runner"
	"tools.xdoubleu.com/wardkeep/sqlite"
)

type memSecrets map[string]string

func (m memSecrets) Get(name string) (string, error) {
	if v, ok := m[name]; ok {
		return v, nil
	}
	return "", local.ErrNoSecret
}

func (m memSecrets) Set(name, value string) error { m[name] = value; return nil }

func (m memSecrets) Delete(name string) error { delete(m, name); return nil }

type noExec struct{}

func (noExec) Exec(context.Context, []string, io.Reader, io.Writer) (int, error) {
	return 0, nil
}

func TestEnsureRunnerPairsOnceAndRepairsAStaleToken(t *testing.T) {
	store, err := sqlite.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	svc := local.NewServices(store, nil)
	secrets := memSecrets{}

	first, err := local.EnsureRunner(t.Context(), svc, secrets)
	require.NoError(t, err)
	again, err := local.EnsureRunner(t.Context(), svc, secrets)
	require.NoError(t, err)
	assert.Equal(t, first, again)

	secrets["runner-token"] = "stale"
	repaired, err := local.EnsureRunner(t.Context(), svc, secrets)
	require.NoError(t, err)
	assert.NotEqual(t, first, repaired)
	_, err = svc.Runners.Authenticate(t.Context(), repaired)
	require.NoError(t, err)
}

func TestNewJobRunnerFollowsTheConfiguredMode(t *testing.T) {
	store, err := sqlite.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	svc := local.NewServices(store, nil)
	log := slog.New(slog.DiscardHandler)

	off, err := local.NewJobRunner(svc, local.Config{}, local.JobOptions{
		Token: "t", DataDir: t.TempDir(), Secrets: memSecrets{}, Exec: noExec{}, Log: log,
	})
	require.NoError(t, err)
	assert.Nil(t, off)

	cfg := local.Config{Mode: runner.ModeOpenCode, Model: "vendor/model"}
	jobs, err := local.NewJobRunner(svc, cfg, local.JobOptions{
		Token: "t", DataDir: t.TempDir(), Secrets: memSecrets{}, Exec: noExec{}, Log: log,
	})
	require.NoError(t, err)
	require.NotNil(t, jobs)
	assert.Equal(t, runner.ModeOpenCode, jobs.Mode())
	assert.Equal(t, "http://"+cfg.ListenAddr(), jobs.BoardURL,
		"jobs reach the board over loopback, apart from the PR links")
	assert.Equal(t, runner.OpenCode{Model: "vendor/model"}, jobs.HarnessFor(nil))

	jobs, err = local.NewJobRunner(
		svc, local.Config{Mode: runner.ModeClaude}, local.JobOptions{
			Token: "t", DataDir: t.TempDir(), Secrets: memSecrets{}, Exec: noExec{}, Log: log,
		})
	require.NoError(t, err)
	assert.Equal(t, runner.ClaudeCode{}, jobs.HarnessFor(nil))
}

// The VM reaches only its egress proxy, on its host-only network's gateway; the
// board listens on loopback. Nothing may put the two on one address or port.
func TestJobVMCannotReachTheBoardPort(t *testing.T) {
	store, err := sqlite.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	svc := local.NewServices(store, nil)
	cfg := local.Config{
		Mode: runner.ModeClaude, Addr: "127.0.0.1:8118",
	}
	_, err = local.NewJobRunner(svc, cfg, local.JobOptions{
		Token: "t", DataDir: t.TempDir(), Secrets: memSecrets{}, Exec: noExec{},
		Log: slog.New(slog.DiscardHandler),
	})
	require.ErrorIs(t, err, local.ErrProxyOnUIPort)

	// The board only binds loopback, so the gateway address is never its own.
	require.Error(t, local.ValidateAddr("192.168.64.1:7878"))
	require.Error(t, local.ValidateAddr("0.0.0.0:7878"))

	// And the proxy refuses the loopback address the board is on.
	proxy, err := vm.NewEgressProxy(vm.EgressConfig{})
	require.NoError(t, err)
	_, _, err = proxy.Listen("127.0.0.1", 0)
	require.Error(t, err)

	ln, err := local.Listen(t.Context(), "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	addr, ok := ln.Addr().(*net.TCPAddr)
	require.True(t, ok)
	assert.True(t, addr.IP.IsLoopback())
}

func TestStopCancelsTheRunningJob(t *testing.T) {
	store, err := sqlite.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	svc := local.NewServices(store, nil)
	ts := httptest.NewServer(
		local.Handler(svc, nil, fstest.MapFS{"index.html": {Data: []byte("x")}},
			slog.New(slog.DiscardHandler)))
	t.Cleanup(ts.Close)
	browser := connecthttp.NewTransport(
		&http.Client{Transport: headerTransport{header: http.Header{
			"Sec-Fetch-Site": {"same-origin"},
		}}}, ts.URL, connecthttp.WithReadMaxBytes(0))
	tasks := factoryv1connect.NewTaskServiceClient(connect.NewClient(browser))
	repos := factoryv1connect.NewRepoServiceClient(connect.NewClient(browser))

	repo, err := repos.CreateRepo(t.Context(), &factoryv1.CreateRepoRequest{
		Repo: &factoryv1.Repo{
			Owner: "acme", Name: "widgets", DefaultBranch: "main", TimeLimitMinutes: 30,
			AutoPickup: true,
		},
	})
	require.NoError(t, err)
	created, err := tasks.CreateTask(t.Context(), &factoryv1.CreateTaskRequest{
		RepoId: repo.Repo.Id, Title: "Do it",
		Status: factoryv1.TaskStatus_TASK_STATUS_BACKLOG,
	})
	require.NoError(t, err)
	_, err = tasks.MoveTask(t.Context(), &factoryv1.MoveTaskRequest{
		Id: created.Task.Id, Status: factoryv1.TaskStatus_TASK_STATUS_READY,
	})
	require.NoError(t, err)

	token, err := local.EnsureRunner(t.Context(), svc, memSecrets{})
	require.NoError(t, err)
	api := local.NewJobAPI(svc, 50*time.Millisecond)
	job, err := api.ClaimJob(t.Context(), token, 1, "claude_code", "")
	require.NoError(t, err)
	require.NotNil(t, job)
	stop, err := api.CheckIn(t.Context(), token, job.ID, "")
	require.NoError(t, err)
	require.False(t, stop)

	_, err = tasks.StopJob(t.Context(), &factoryv1.StopJobRequest{TaskId: created.Task.Id})
	require.NoError(t, err)

	stop, err = api.CheckIn(t.Context(), token, job.ID, "")
	require.NoError(t, err)
	assert.True(t, stop, "the runner learns of the stop on its next check-in")
	got, err := tasks.GetTask(t.Context(), &factoryv1.GetTaskRequest{Id: created.Task.Id})
	require.NoError(t, err)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_NEEDS_YOU, got.Task.Status)
}

func TestStartJobsRunsTheLoopUntilStopped(t *testing.T) {
	store, err := sqlite.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	svc := local.NewServices(store, nil)
	log := slog.New(slog.DiscardHandler)

	stop, err := local.StartJobs(
		t.Context(), svc, local.Config{}, local.JobOptions{
			DataDir: t.TempDir(), Secrets: memSecrets{}, Exec: noExec{}, Log: log,
		})
	require.NoError(t, err)
	stop()

	secrets := memSecrets{}
	settings := local.NewSettings(local.Config{}, filepath.Join(t.TempDir(), "c.json"),
		secrets, nil)
	stop, err = local.StartJobs(t.Context(), svc,
		local.Config{Mode: runner.ModeClaude}, local.JobOptions{
			Settings: settings, DataDir: t.TempDir(), Secrets: secrets,
			Exec: noExec{}, Log: log,
		})
	require.NoError(t, err)
	assert.NotEmpty(t, secrets["runner-token"])
	stop()
}

func TestJobRunnerReadsItsSecretsAndBuildsAProxy(t *testing.T) {
	store, err := sqlite.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	secrets := memSecrets{"claude": "tok"}
	jobs, err := local.NewJobRunner(
		local.NewServices(store, nil), local.Config{Mode: runner.ModeClaude},
		local.JobOptions{
			Token: "t", DataDir: t.TempDir(), Secrets: secrets, Exec: noExec{},
			Log: slog.New(slog.DiscardHandler),
		})
	require.NoError(t, err)

	got, err := jobs.ClaudeToken()
	require.NoError(t, err)
	assert.Equal(t, "tok", got)
	_, err = jobs.OpenRouterKey()
	require.ErrorIs(t, err, local.ErrNoSecret)

	proxy, err := jobs.Proxy(&runner.ClaimedJob{}, nil, nil)
	require.NoError(t, err)
	assert.NotNil(t, proxy)
	allowed, err := jobs.Allowed()
	require.NoError(t, err)
	assert.Empty(t, allowed, "a board with no repos approves none")
}

func TestStopJobRefusesWhatIsNotAJob(t *testing.T) {
	b := newBoard(t)
	task := b.newTask(t)
	_, err := b.tasks.StopJob(t.Context(), &factoryv1.StopJobRequest{TaskId: "T-999"})
	require.Error(t, err)
	_, err = b.tasks.StopJob(t.Context(), &factoryv1.StopJobRequest{TaskId: task.Id})
	require.Error(t, err, "no queued or running job")
	_, err = b.scriptTasks.StopJob(t.Context(), &factoryv1.StopJobRequest{TaskId: task.Id})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}
