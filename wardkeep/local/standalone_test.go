//nolint:exhaustruct // fixtures set only the fields a case needs
package local_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/wardkeep/gen/factory/v1"
	"tools.xdoubleu.com/wardkeep/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/runner"
	"tools.xdoubleu.com/wardkeep/sqlite"
)

// agentSandbox stands in for the job VM: it commits a file as the agent would and
// writes the outcome.
type agentSandbox struct{}

func (agentSandbox) Run(_ context.Context, spec runner.SandboxSpec) (int, error) {
	_, _ = io.WriteString(spec.Log, `{"type":"system","session_id":"sess-1"}`+"\n")
	_ = os.WriteFile(filepath.Join(spec.CloneDir, "docs.txt"), []byte("docs"), 0o600)
	for _, args := range [][]string{
		{"add", "-A"},
		{"-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-m", "docs"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = spec.CloneDir
		_ = cmd.Run()
	}
	_ = os.WriteFile(filepath.Join(spec.OutcomeDir, "outcome.md"),
		[]byte("Write docs\n\nDone.\n\nChecks: lint=pass"), 0o600)
	return 0, nil
}

// noProxy is an egress proxy that listens nowhere.
type noProxy struct{}

func (noProxy) Listen(string, int) (func(), string, error) {
	return func() {}, "127.0.0.1:0", nil
}

// bareRemote is a bare repo with one commit on main, standing in for GitHub.
func bareRemote(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	work := filepath.Join(root, "work")
	require.NoError(t, os.MkdirAll(work, 0o700))
	git := func(dir string, args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=a",
			"-c", "user.email=a@example.com", "-c", "init.defaultBranch=main"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	git(work, "init")
	require.NoError(t, os.WriteFile(filepath.Join(work, "README"), []byte("hi"), 0o600))
	git(work, "add", ".")
	git(work, "commit", "-m", "first")
	bare := filepath.Join(root, "remote.git")
	git(root, "clone", "--bare", work, bare)
	return bare
}

// TestStandaloneTaskRunsToAnOpenedPullRequest is the standalone gate: a task moved
// to Ready on the local board runs through the engine and its pull request is
// opened with the host's `gh` login, while no server is configured and the one
// named in the config is never contacted.
func TestStandaloneTaskRunsToAnOpenedPullRequest(t *testing.T) {
	ctx := t.Context()
	var mu sync.Mutex
	var serverHits int
	server := httptest.NewServer(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) {
			mu.Lock()
			serverHits++
			mu.Unlock()
		}))
	serverURL := server.URL
	server.Close() // unreachable: the product must not need it

	var opened struct {
		sync.Mutex
		auth string
		body map[string]any
	}
	gh := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter, r *http.Request,
	) {
		if r.URL.Path != "/repos/acme/widgets/pulls" {
			http.NotFound(w, r)
			return
		}
		opened.Lock()
		opened.auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&opened.body)
		opened.Unlock()
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"html_url":"https://github.com/acme/widgets/pull/7"}`)
	}))
	t.Cleanup(gh.Close)

	store, err := sqlite.Open(ctx, ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	accounts := local.NewJobAccounts()
	svc := local.NewServices(store, accounts)
	ts := httptest.NewServer(local.Handler(svc, accounts,
		fstest.MapFS{"index.html": {Data: []byte("x")}}, slog.New(slog.DiscardHandler)))
	t.Cleanup(ts.Close)
	browser := connecthttp.NewTransport(
		&http.Client{Transport: headerTransport{header: http.Header{
			"Sec-Fetch-Site": {"same-origin"},
		}}}, ts.URL, connecthttp.WithReadMaxBytes(0))
	tasks := factoryv1connect.NewTaskServiceClient(connect.NewClient(browser))
	repos := factoryv1connect.NewRepoServiceClient(connect.NewClient(browser))

	repo, err := repos.CreateRepo(ctx, &factoryv1.CreateRepoRequest{Repo: &factoryv1.Repo{
		Owner: "acme", Name: "widgets", DefaultBranch: "main", TimeLimitMinutes: 30,
		AutoPickup: true,
	}})
	require.NoError(t, err)
	created, err := tasks.CreateTask(ctx, &factoryv1.CreateTaskRequest{
		RepoId: repo.Repo.Id, Title: "Write docs",
		Status: factoryv1.TaskStatus_TASK_STATUS_BACKLOG,
	})
	require.NoError(t, err)
	_, err = tasks.MoveTask(ctx, &factoryv1.MoveTaskRequest{
		Id: created.Task.Id, Status: factoryv1.TaskStatus_TASK_STATUS_READY,
	})
	require.NoError(t, err)

	secrets := memSecrets{"claude": "tok"}
	token, err := local.EnsureRunner(ctx, svc, secrets)
	require.NoError(t, err)
	remote := bareRemote(t)
	jobs, err := local.NewJobRunner(svc,
		local.Config{Mode: runner.ModeClaude, Server: serverURL},
		local.JobOptions{
			Token: token, DataDir: t.TempDir(), Secrets: secrets,
			Exec: &fakeExec{out: "gho_host\n"}, Log: slog.New(slog.DiscardHandler),
		})
	require.NoError(t, err)
	jobs.Sandbox = agentSandbox{}
	jobs.Git.RemoteURL = func(string, string) string { return remote }
	jobs.GitHub = &runner.GitHubClient{BaseURL: gh.URL, HTTP: gh.Client()}
	jobs.Proxy = func(
		*runner.ClaimedJob, []runner.MCPServer, []runner.CredentialRoute,
	) (runner.ProxyListener, error) {
		return noProxy{}, nil
	}
	jobs.StopVMs, jobs.SweepVMs, jobs.Sessions = nil, nil, nil
	jobs.CheckInEvery, jobs.Minute = 10*time.Millisecond, time.Second

	loopCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); _ = jobs.Loop(loopCtx) }()
	t.Cleanup(func() { cancel(); <-done })

	var last *factoryv1.GetTaskResponse
	require.Eventually(t, func() bool {
		got, getErr := tasks.GetTask(ctx, &factoryv1.GetTaskRequest{Id: created.Task.Id})
		last = got
		return getErr == nil && got.Task.GetPrUrl() != ""
	}, 30*time.Second, 50*time.Millisecond)
	t.Log(last)

	assert.Equal(t, "https://github.com/acme/widgets/pull/7", last.Task.GetPrUrl())
	opened.Lock()
	defer opened.Unlock()
	assert.Equal(t, "Bearer gho_host", opened.auth, "the host's gh login opens the PR")
	assert.Equal(t, "Write docs", opened.body["title"])
	mu.Lock()
	defer mu.Unlock()
	assert.Zero(t, serverHits, "no server is contacted")
}
