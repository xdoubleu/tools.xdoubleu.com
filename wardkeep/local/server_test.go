package local_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/wardkeep/gen/factory/v1"
	"tools.xdoubleu.com/wardkeep/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/sqlite"
)

func TestValidateAddr(t *testing.T) {
	for _, addr := range []string{
		"127.0.0.1:7878", "[::1]:7878", "localhost:80", "127.0.0.1:0",
	} {
		require.NoError(t, local.ValidateAddr(addr), addr)
	}
	for _, addr := range []string{
		"0.0.0.0:7878", ":7878", "[::]:7878", "192.168.1.5:7878", "example.com:80",
		"10.0.0.1:1",
	} {
		require.ErrorIs(t, local.ValidateAddr(addr), local.ErrNotLoopback, addr)
	}
	require.Error(t, local.ValidateAddr("no-port"))
}

func TestListenRefusesNonLoopback(t *testing.T) {
	ln, err := local.Listen(t.Context(), "0.0.0.0:0")
	require.ErrorIs(t, err, local.ErrNotLoopback)
	assert.Nil(t, ln)

	ln, err = local.Listen(t.Context(), "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, ln.Close())
}

// headerTransport adds the headers a browser sends from the board's own page.
type headerTransport struct {
	header http.Header
}

func (h headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for k, v := range h.header {
		r.Header[k] = v
	}
	return http.DefaultTransport.RoundTrip(r)
}

type board struct {
	url   string
	tasks factoryv1connect.TaskServiceClient
	repos factoryv1connect.RepoServiceClient
	// script has no browser headers, like curl.
	scriptTasks factoryv1connect.TaskServiceClient
}

func newBoard(t *testing.T) *board {
	t.Helper()
	store, err := sqlite.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	ui := fstest.MapFS{
		"index.html":    {Data: []byte("<html>board</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
		"theme-init.js": {Data: []byte("theme()")},
	}
	h := local.Handler(
		local.NewServices(store, nil), nil, ui, slog.New(slog.DiscardHandler))
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)

	client := func(header http.Header) *connect.Client {
		return connect.NewClient(connecthttp.NewTransport(
			&http.Client{Transport: headerTransport{header: header}}, ts.URL,
			connecthttp.WithReadMaxBytes(0)))
	}
	browser := client(http.Header{"Sec-Fetch-Site": {"same-origin"}})
	return &board{
		url:         ts.URL,
		tasks:       factoryv1connect.NewTaskServiceClient(browser),
		repos:       factoryv1connect.NewRepoServiceClient(browser),
		scriptTasks: factoryv1connect.NewTaskServiceClient(client(http.Header{})),
	}
}

func (b *board) newTask(t *testing.T) *factoryv1.Task {
	t.Helper()
	ctx := t.Context()
	repo, err := b.repos.CreateRepo(
		ctx,
		&factoryv1.CreateRepoRequest{Repo: &factoryv1.Repo{
			Owner: "acme", Name: "widgets", DefaultBranch: "main", TimeLimitMinutes: 30,
		}},
	)
	require.NoError(t, err)
	created, err := b.tasks.CreateTask(ctx, &factoryv1.CreateTaskRequest{
		RepoId: repo.Repo.Id, Title: "Write docs", Body: "Plain text",
		Status: factoryv1.TaskStatus_TASK_STATUS_BACKLOG,
	})
	require.NoError(t, err)
	return created.Task
}

func TestOnlyTheBoardCanMoveATaskToReady(t *testing.T) {
	b := newBoard(t)
	task := b.newTask(t)
	ready := &factoryv1.MoveTaskRequest{
		Id: task.Id, Status: factoryv1.TaskStatus_TASK_STATUS_READY,
	}

	_, err := b.scriptTasks.MoveTask(t.Context(), ready)
	require.Error(t, err)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	got, err := b.tasks.GetTask(t.Context(), &factoryv1.GetTaskRequest{Id: task.Id})
	require.NoError(t, err)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_BACKLOG, got.Task.Status)

	moved, err := b.tasks.MoveTask(t.Context(), ready)
	require.NoError(t, err)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_READY, moved.Task.Status)
}

func TestBoardRoundTrip(t *testing.T) {
	b := newBoard(t)
	ctx := t.Context()
	task := b.newTask(t)

	_, err := b.tasks.AddComment(
		ctx,
		&factoryv1.AddCommentRequest{TaskId: task.Id, Body: "hi"},
	)
	require.NoError(t, err)
	updated, err := b.tasks.UpdateTask(ctx, &factoryv1.UpdateTaskRequest{
		Id: task.Id, Title: "Write more docs", Body: "x",
		Priority: factoryv1.TaskPriority_TASK_PRIORITY_P1, Labels: []string{"docs"},
	})
	require.NoError(t, err)
	assert.Equal(t, "Write more docs", updated.Task.Title)

	waiting, err := b.tasks.MoveTask(ctx, &factoryv1.MoveTaskRequest{
		Id: task.Id, Status: factoryv1.TaskStatus_TASK_STATUS_WAITING,
		Wait: &factoryv1.WaitParams{Kind: factoryv1.WaitKind_WAIT_KIND_OWNER, Text: "ask"},
	})
	require.NoError(t, err)
	assert.Equal(t, factoryv1.WaitKind_WAIT_KIND_OWNER, waiting.Task.Wait.Kind)

	detail, err := b.tasks.GetTask(ctx, &factoryv1.GetTaskRequest{Id: task.Id})
	require.NoError(t, err)
	assert.Len(t, detail.Comments, 1)

	list, err := b.tasks.ListTasks(ctx, &factoryv1.ListTasksRequest{})
	require.NoError(t, err)
	assert.Len(t, list.Tasks, 1)
	list, err = b.tasks.ListTasks(ctx, &factoryv1.ListTasksRequest{
		Status: factoryv1.TaskStatus_TASK_STATUS_DONE,
	})
	require.NoError(t, err)
	assert.Empty(t, list.Tasks)

	repos, err := b.repos.ListRepos(ctx, &factoryv1.ListReposRequest{})
	require.NoError(t, err)
	require.Len(t, repos.Repos, 1)
	repo := repos.Repos[0]
	repo.AutoPickup = true
	saved, err := b.repos.UpdateRepo(ctx, &factoryv1.UpdateRepoRequest{Repo: repo})
	require.NoError(t, err)
	assert.True(t, saved.Repo.AutoPickup)
}

func TestErrorsMapToConnectCodes(t *testing.T) {
	b := newBoard(t)
	ctx := t.Context()

	_, err := b.tasks.GetTask(ctx, &factoryv1.GetTaskRequest{Id: "T-999"})
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	_, err = b.tasks.GetTask(ctx, &factoryv1.GetTaskRequest{Id: "nope"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	_, err = b.tasks.CreateTask(
		ctx,
		&factoryv1.CreateTaskRequest{RepoId: "bad", Title: "t"},
	)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	_, err = b.repos.UpdateRepo(
		ctx,
		&factoryv1.UpdateRepoRequest{Repo: &factoryv1.Repo{Id: "bad"}},
	)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	repo := &factoryv1.Repo{
		Owner:            "acme",
		Name:             "w",
		DefaultBranch:    "main",
		TimeLimitMinutes: 5,
	}
	_, err = b.repos.CreateRepo(ctx, &factoryv1.CreateRepoRequest{Repo: repo})
	require.NoError(t, err)
	_, err = b.repos.CreateRepo(ctx, &factoryv1.CreateRepoRequest{Repo: repo})
	assert.Equal(t, connect.CodeAlreadyExists, connect.CodeOf(err))

	_, err = b.tasks.RunTask(ctx, &factoryv1.RunTaskRequest{})
	assert.Equal(t, connect.CodeUnimplemented, connect.CodeOf(err))
}

func TestRepoSettingsNeedTheBoard(t *testing.T) {
	b := newBoard(t)
	script := factoryv1connect.NewRepoServiceClient(connect.NewClient(
		connecthttp.NewTransport(http.DefaultClient, b.url, connecthttp.WithReadMaxBytes(0))))
	_, err := script.CreateRepo(t.Context(), &factoryv1.CreateRepoRequest{
		Repo: &factoryv1.Repo{
			Owner:            "a",
			Name:             "b",
			DefaultBranch:    "main",
			TimeLimitMinutes: 5,
		},
	})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}

func get(t *testing.T, url, host string) (int, string, http.Header) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	require.NoError(t, err)
	if host != "" {
		req.Host = host
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return res.StatusCode, string(body), res.Header
}

func TestServesTheSPA(t *testing.T) {
	b := newBoard(t)

	status, body, _ := get(t, b.url+"/", "")
	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, "board")

	_, body, _ = get(t, b.url+"/factory/T-1", "")
	assert.Contains(t, body, "<html>board</html>", "a client route gets index.html")

	_, body, _ = get(t, b.url+"/assets/app.js", "")
	assert.Equal(t, "console.log(1)", body)
	_, body, _ = get(t, b.url+"/theme-init.js", "")
	assert.Equal(t, "theme()", body)

	status, body, header := get(t, b.url+"/env.js", "")
	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, `API_URL:""`)
	assert.Contains(t, header.Get("Content-Type"), "javascript")
}

func TestRefusesAForeignHost(t *testing.T) {
	b := newBoard(t)
	for _, host := range []string{"evil.example.com", "evil.example.com:7878"} {
		status, _, _ := get(t, b.url+"/", host)
		assert.Equal(t, http.StatusForbidden, status, host)
	}
	status, _, _ := get(t, b.url+"/", "localhost:7878")
	assert.Equal(t, http.StatusOK, status)
	status, _, _ = get(t, b.url+"/", "[::1]:7878")
	assert.Equal(t, http.StatusOK, status)
	status, _, _ = get(t, b.url+"/", "127.0.0.1")
	assert.Equal(t, http.StatusOK, status)
}

func TestServeStopsWithItsContext(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- local.Serve(ctx, ln, http.NotFoundHandler()) }()
	cancel()
	require.NoError(t, <-done)
}

func TestServeReportsAClosedListener(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, ln.Close())
	require.Error(t, local.Serve(t.Context(), ln, http.NotFoundHandler()))
}

func TestReadyRefusesDependenciesNoTaskTracks(t *testing.T) {
	b := newBoard(t)
	ctx := t.Context()
	task := b.newTask(t)
	ready := &factoryv1.MoveTaskRequest{
		Id: task.Id, Status: factoryv1.TaskStatus_TASK_STATUS_READY,
	}

	for _, body := range []string{
		"Part of Feed (T-1).\nDepends on slice 1/5\n\nwork",
		"Depends on: T-999\n\nwork",
	} {
		_, err := b.tasks.UpdateTask(ctx, &factoryv1.UpdateTaskRequest{
			Id: task.Id, Title: task.Title, Body: body,
		})
		require.NoError(t, err)
		_, err = b.tasks.MoveTask(ctx, ready)
		require.Error(t, err, body)
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	}

	_, err := b.tasks.UpdateTask(ctx, &factoryv1.UpdateTaskRequest{
		Id: task.Id, Title: task.Title,
		Body: "Depends on: T-1\n\nwork",
	})
	require.NoError(t, err)
	_, err = b.tasks.MoveTask(ctx, ready)
	require.NoError(t, err)
}

func TestArchiveRepoNeedsTheBoardAndHidesTheRepo(t *testing.T) {
	b := newBoard(t)
	task := b.newTask(t)
	got, err := b.tasks.GetTask(t.Context(), &factoryv1.GetTaskRequest{Id: task.Id})
	require.NoError(t, err)
	script := factoryv1connect.NewRepoServiceClient(connect.NewClient(
		connecthttp.NewTransport(http.DefaultClient, b.url, connecthttp.WithReadMaxBytes(0))))
	req := &factoryv1.ArchiveRepoRequest{Id: got.Task.RepoId}

	_, err = script.ArchiveRepo(t.Context(), req)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	_, err = b.repos.ArchiveRepo(t.Context(), &factoryv1.ArchiveRepoRequest{Id: "bad"})
	require.Error(t, err)

	_, err = b.repos.ArchiveRepo(t.Context(), req)
	require.NoError(t, err)
	list, err := b.repos.ListRepos(t.Context(), &factoryv1.ListReposRequest{})
	require.NoError(t, err)
	assert.Empty(t, list.Repos)
}
