package local_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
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
)

// syncBuffer is a writer the server and the test share.
type syncBuffer struct {
	mu  sync.Mutex
	buf []byte
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	return len(p), nil
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

func testConfig(addr, dir string) local.Config {
	return local.Config{
		Addr: addr, DataDir: dir, Server: "", Mode: "", Model: "", Image: "", MCP: nil,
		Relay: "", RelayCode: "",
		Sentry: local.SentryConfig{BaseURL: "", Org: "", Projects: nil},
	}
}

var urlPattern = regexp.MustCompile(`http://\S+`)

// runBoard starts the app on a free loopback port and returns its URL and a stop
// function that waits for it to end.
func runBoard(t *testing.T, cfg local.Config, configPath string) (string, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	out := new(syncBuffer)
	done := make(chan error, 1)
	ui := fstest.MapFS{"index.html": {Data: []byte("board")}}
	go func() { done <- local.Run(ctx, cfg, configPath, ui, out) }()

	require.Eventually(t, func() bool { return urlPattern.MatchString(out.String()) },
		5*time.Second, 5*time.Millisecond)
	return urlPattern.FindString(out.String()), func() {
		cancel()
		require.NoError(t, <-done)
	}
}

func TestTasksPersistAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := testConfig("127.0.0.1:0", filepath.Join(dir, "data"))
	browser := &http.Client{Transport: headerTransport{
		header: http.Header{"Sec-Fetch-Site": {"same-origin"}},
	}}

	url, stop := runBoard(t, cfg, cfgPath)
	transport := connecthttp.NewTransport(browser, url, connecthttp.WithReadMaxBytes(0))
	repos := factoryv1connect.NewRepoServiceClient(connect.NewClient(transport))
	tasks := factoryv1connect.NewTaskServiceClient(connect.NewClient(transport))
	repo, err := repos.CreateRepo(
		t.Context(),
		&factoryv1.CreateRepoRequest{Repo: &factoryv1.Repo{
			Owner: "acme", Name: "widgets", DefaultBranch: "main", TimeLimitMinutes: 30,
		}},
	)
	require.NoError(t, err)
	_, err = tasks.CreateTask(t.Context(), &factoryv1.CreateTaskRequest{
		RepoId: repo.Repo.Id, Title: "Survives a restart",
		Status: factoryv1.TaskStatus_TASK_STATUS_BACKLOG,
	})
	require.NoError(t, err)
	stop()

	url, stop = runBoard(t, cfg, cfgPath)
	defer stop()
	transport = connecthttp.NewTransport(browser, url, connecthttp.WithReadMaxBytes(0))
	tasks = factoryv1connect.NewTaskServiceClient(connect.NewClient(transport))
	list, err := tasks.ListTasks(t.Context(), &factoryv1.ListTasksRequest{})
	require.NoError(t, err)
	require.Len(t, list.Tasks, 1)
	assert.Equal(t, "Survives a restart", list.Tasks[0].Title)
}

func TestRunRefusesANonLoopbackAddress(t *testing.T) {
	dir := t.TempDir()
	err := local.Run(t.Context(), testConfig("0.0.0.0:0", dir),
		filepath.Join(dir, "config.json"), fstest.MapFS{}, new(syncBuffer))
	require.ErrorIs(t, err, local.ErrNotLoopback)
	_, statErr := os.Stat(filepath.Join(dir, "wardkeep.db"))
	assert.ErrorIs(
		t,
		statErr,
		os.ErrNotExist,
		"nothing is opened before the address is checked",
	)
}

func TestRunReportsAnUnusableDataDir(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	err := local.Run(
		t.Context(),
		testConfig("127.0.0.1:0", filepath.Join(file, "d")),
		filepath.Join(file, "config.json"),
		fstest.MapFS{},
		new(syncBuffer),
	)
	require.Error(t, err)

	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "wardkeep.db"), 0o700))
	err = local.Run(t.Context(), testConfig("127.0.0.1:0", dir),
		filepath.Join(dir, "config.json"), fstest.MapFS{}, new(syncBuffer))
	require.Error(t, err, "a directory is not a database")
}

func TestRunSecurityFailsWithoutMacOS(t *testing.T) {
	_, _, err := local.RunSecurity("find-generic-password")
	require.Error(t, err)
}
