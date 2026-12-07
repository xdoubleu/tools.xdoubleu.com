package local_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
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
	"tools.xdoubleu.com/wardkeep/relay"
	"tools.xdoubleu.com/wardkeep/sqlite"
)

func TestTunnelAllowed(t *testing.T) {
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{"GET", "/", true},
		{"GET", "/assets/app.js", true},
		{"GET", "/env.js?x=1", true},
		{"GET", "/settings", false},
		{"GET", "/settings/api", false},
		{"POST", "/factory.v1.TaskService/MoveTask", true},
		{"POST", "/factory.v1.TaskService/StopJob", true},
		{"POST", "/factory.v1.TaskService/CreateTask", false},
		{"POST", "/factory.v1.RepoService/UpdateRepo", false},
		{"POST", "/factory.v1.ChatService/StartChat", false},
		{"PUT", "/settings/api/secrets/claude", false},
		{"DELETE", "/settings/api/mcp/x", false},
	} {
		assert.Equal(t, c.want, local.TunnelAllowed(c.method, c.path), c.method+" "+c.path)
	}
}

func relayServer(t *testing.T) (*relay.Relay, *httptest.Server) {
	t.Helper()
	r := relay.New("/relay/board")
	mux := http.NewServeMux()
	r.Mount(mux, "/relay", func(next http.HandlerFunc) http.HandlerFunc { return next })
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return r, ts
}

func TestPhoneControlsTheLocalBoardThroughTheRelay(t *testing.T) {
	store, err := sqlite.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	ui := fstest.MapFS{"index.html": {Data: []byte(`<script src="/env.js"></script>`)}}
	handler := local.Handler(
		local.NewServices(store, nil), nil, ui, slog.New(slog.DiscardHandler))

	// The board's own tasks, filed on the machine.
	direct := httptest.NewServer(handler)
	t.Cleanup(direct.Close)
	own := connect.NewClient(connecthttp.NewTransport(
		&http.Client{Transport: headerTransport{
			header: http.Header{"Sec-Fetch-Site": {"same-origin"}},
		}}, direct.URL, connecthttp.WithReadMaxBytes(0)))
	b := &board{
		url:         direct.URL,
		tasks:       factoryv1connect.NewTaskServiceClient(own),
		repos:       factoryv1connect.NewRepoServiceClient(own),
		scriptTasks: nil,
	}
	task := b.newTask(t)

	r, ts := relayServer(t)
	secrets := memSecrets{}
	cfg := relayConfig(ts.URL+"/relay", r.NewCode())
	stop := local.StartTunnel(
		t.Context(), cfg, "127.0.0.1:7878", handler, secrets, slog.New(slog.DiscardHandler))
	t.Cleanup(stop)
	assert.Contains(t, secrets, "relay-token")

	// The phone: a browser on the relay with the owner's login.
	phone := func(header http.Header) factoryv1connect.TaskServiceClient {
		return factoryv1connect.NewTaskServiceClient(connect.NewClient(
			connecthttp.NewTransport(
				&http.Client{Transport: headerTransport{header: header}},
				ts.URL+"/relay/board", connecthttp.WithReadMaxBytes(0))))
	}
	browser := phone(http.Header{"Sec-Fetch-Site": {"same-origin"}})
	ctx := t.Context()

	list, err := browser.ListTasks(ctx, &factoryv1.ListTasksRequest{})
	require.NoError(t, err)
	require.Len(t, list.Tasks, 1)

	ready := &factoryv1.MoveTaskRequest{
		Id: task.Id, Status: factoryv1.TaskStatus_TASK_STATUS_READY,
	}
	_, err = phone(http.Header{"Authorization": {"Bearer agent"}}).MoveTask(ctx, ready)
	require.Error(t, err)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))

	moved, err := browser.MoveTask(ctx, ready)
	require.NoError(t, err)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_READY, moved.Task.Status)

	// Settings stay on the machine.
	resp, err := http.Get(ts.URL + "/relay/board/settings/api")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// A page loads through the prefix.
	resp, err = http.Get(ts.URL + "/relay/board/")
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, `<script src="/relay/board/env.js"></script>`,
		strings.TrimSpace(string(body)))

	// A second start with the same code reuses the stored token.
	stop()
	used := relayConfig(ts.URL+"/relay", "USED")
	again := local.StartTunnel(
		t.Context(), used, "127.0.0.1:7878", handler, memSecrets{},
		slog.New(slog.DiscardHandler))
	again()
}

func TestTunnelNeverBlocksTheBoard(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	noop := http.NotFoundHandler()

	local.StartTunnel(t.Context(), emptyConfig(), "h", noop, memSecrets{}, logger)()

	// A code the relay does not know: no tunnel, no failure.
	_, ts := relayServer(t)
	secrets := memSecrets{}
	nope := relayConfig(ts.URL+"/relay", "NOPE")
	local.StartTunnel(t.Context(), nope, "h", noop, secrets, logger)()
	assert.Empty(t, secrets)

	// A relay that is down: the tunnel retries quietly and stops on cancel.
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	stop := local.StartTunnel(t.Context(), relayConfig(down.URL, ""),
		"h", noop, memSecrets{"relay-token": "wkt_x"}, logger)
	time.Sleep(20 * time.Millisecond)
	stop()
}

func TestPairRelayRefusesABadCode(t *testing.T) {
	_, ts := relayServer(t)
	_, err := local.PairRelay(t.Context(), http.DefaultClient, ts.URL+"/relay", "NOPE")
	require.Error(t, err)
	_, err = local.PairRelay(t.Context(), http.DefaultClient, "http://127.0.0.1:1", "x")
	require.Error(t, err)
}

func relayConfig(url, code string) local.Config {
	cfg := emptyConfig()
	cfg.Relay, cfg.RelayCode = url, code
	return cfg
}
