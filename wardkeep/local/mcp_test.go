//nolint:exhaustruct // fixtures set only the fields a case needs
package local_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/vm"
	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/runner"
	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/sqlite"
)

func boardAdmin() models.Actor {
	return models.Actor{Kind: models.ActorHuman, ID: "local", Browser: true, Admin: true}
}

// mcpFixture is a board with one running job holding board credentials.
type mcpFixture struct {
	svc      *services.Services
	accounts *local.JobAccounts
	api      *local.JobAPI
	token    string
	job      *runner.ClaimedJob
	url      string
	repoID   string
	other    models.Task
}

func newMCPFixture(t *testing.T) *mcpFixture {
	t.Helper()
	ctx := t.Context()
	store, err := sqlite.Open(ctx, ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	accounts := local.NewJobAccounts()
	svc := local.NewServices(store, accounts)

	_, code, err := svc.Runners.Create(ctx, boardAdmin(), "mac",
		func(context.Context) error { return nil })
	require.NoError(t, err)
	token, _, err := svc.Runners.Pair(ctx, code, "v1")
	require.NoError(t, err)
	repo, err := store.Repos.Create(ctx, models.Repo{
		Owner: "o", Name: "n", DefaultBranch: "main", TimeLimitMinutes: 60,
	})
	require.NoError(t, err)
	task, err := store.Tasks.Create(ctx, models.Task{
		RepoID: repo.ID, Title: "do it", Priority: models.PriorityP2,
	}, boardAdmin())
	require.NoError(t, err)
	other, err := store.Tasks.Create(ctx, models.Task{
		RepoID: repo.ID, Title: "other", Priority: models.PriorityP2,
	}, boardAdmin())
	require.NoError(t, err)
	_, err = svc.Jobs.Run(ctx, boardAdmin(), task.ID)
	require.NoError(t, err)

	api := local.NewJobAPI(svc, 20*time.Millisecond)
	job, err := api.ClaimJob(ctx, token, 1, "claude_code", "")
	require.NoError(t, err)
	require.True(t, job.HasBoard())

	ts := httptest.NewServer(local.Handler(svc, accounts,
		fstest.MapFS{"index.html": {Data: []byte("x")}}, nil))
	t.Cleanup(ts.Close)
	return &mcpFixture{
		svc: svc, accounts: accounts, api: api, token: token, job: job, url: ts.URL,
		repoID: repo.ID.String(), other: *other,
	}
}

// bearer adds the token to each request, as the job's egress proxy does.
type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func (f *mcpFixture) session(t *testing.T, token string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:   f.url + "/apps/mcp",
		HTTPClient: &http.Client{Transport: bearer{token: token}},
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func (f *mcpFixture) mint(t *testing.T) string {
	t.Helper()
	source := &runner.MCPTokenSource{
		ServerURL: f.url, ClientID: f.job.MCPClientID, ClientSecret: f.job.MCPClientSecret,
	}
	token, err := source.Token(t.Context())
	require.NoError(t, err)
	return token
}

func call(
	t *testing.T, s *mcp.ClientSession, name string, args map[string]any,
) (string, bool) {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	var text strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	return text.String(), res.IsError
}

func TestMCPJobFilesAndCommentsButCannotMove(t *testing.T) {
	f := newMCPFixture(t)
	s := f.session(t, f.mint(t))

	out, isErr := call(t, s, "factory_create_task", map[string]any{
		"repo_id": "o/n", "title": "follow-up",
	})
	require.False(t, isErr, out)
	assert.Contains(t, out, "follow-up")

	out, isErr = call(t, s, "factory_comment_task", map[string]any{
		"task_id": f.job.TaskID, "body": "progress",
	})
	require.False(t, isErr, out)
	assert.Contains(t, out, "progress")

	out, isErr = call(t, s, "factory_move_task", map[string]any{
		"id": models.TaskRef(f.other.Number), "status": "ready",
	})
	assert.True(t, isErr)
	assert.Contains(t, out, "a job can't move tasks")

	out, isErr = call(t, s, "factory_list_tasks", map[string]any{})
	require.False(t, isErr, out)
	var listed struct {
		Tasks []map[string]any `json:"tasks"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &listed))
	assert.NotEmpty(t, listed.Tasks)

	out, isErr = call(t, s, "factory_list_repos", map[string]any{})
	require.False(t, isErr, out)
	assert.Contains(t, out, `"owner":"o"`)
}

func TestMCPTokenStopsWorkingWhenTheJobEnds(t *testing.T) {
	f := newMCPFixture(t)
	token := f.mint(t)
	s := f.session(t, token)
	_, isErr := call(t, s, "factory_list_repos", map[string]any{})
	require.False(t, isErr)

	require.NoError(t, f.api.CompleteJob(t.Context(), f.token, f.job.ID,
		runner.JobEnd{Outcome: "done", Succeeded: true}))

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		f.url+"/apps/mcp", strings.NewReader("{}"))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	source := &runner.MCPTokenSource{
		ServerURL: f.url, ClientID: f.job.MCPClientID, ClientSecret: f.job.MCPClientSecret,
	}
	_, err = source.Token(t.Context())
	require.Error(t, err)
}

func TestMCPRefusesWithoutAValidToken(t *testing.T) {
	f := newMCPFixture(t)
	for _, auth := range []string{"", "Bearer nope", "Basic abc"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
			f.url+"/apps/mcp", strings.NewReader("{}"))
		require.NoError(t, err)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, auth)
	}
}

func TestMCPTokenEndpointChecksTheClient(t *testing.T) {
	f := newMCPFixture(t)
	post := func(user, pass, grant string) int {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
			f.url+"/oauth/token",
			strings.NewReader(url.Values{"grant_type": {grant}}.Encode()))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if user != "" {
			req.SetBasicAuth(user, pass)
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	assert.Equal(t, http.StatusOK,
		post(f.job.MCPClientID, f.job.MCPClientSecret, "client_credentials"))
	assert.Equal(t, http.StatusUnauthorized,
		post(f.job.MCPClientID, "wrong", "client_credentials"))
	assert.Equal(t, http.StatusBadRequest, post("", "", "client_credentials"))
	assert.Equal(t, http.StatusBadRequest,
		post(f.job.MCPClientID, f.job.MCPClientSecret, "password"))
}

// The job's egress proxy reaches the board's MCP path on the host and nothing else
// there: not the token endpoint, the RPCs or the UI.
func TestMCPProxyReachesOnlyTheMCPPath(t *testing.T) {
	f := newMCPFixture(t)
	source := &runner.MCPTokenSource{
		ServerURL: f.url, ClientID: f.job.MCPClientID, ClientSecret: f.job.MCPClientSecret,
	}
	proxy, err := vm.NewEgressProxy(vm.EgressConfig{
		Server: f.url, MCPToken: source.Token, MCPRejected: source.Invalidate,
	})
	require.NoError(t, err)
	ts := httptest.NewServer(proxy)
	t.Cleanup(ts.Close)

	client := mcp.NewClient(&mcp.Implementation{Name: "vm", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint: ts.URL + "/mcp",
	}, nil)
	require.NoError(t, err, "the VM holds no token: the proxy adds it")
	t.Cleanup(func() { _ = session.Close() })
	out, isErr := call(t, session, "factory_list_repos", map[string]any{})
	require.False(t, isErr, out)

	paths := []string{
		"/oauth/token", "/apps/mcp", "/factory.v1.TaskService/ListTasks", "/",
	}
	for _, path := range paths {
		resp, getErr := http.Get(ts.URL + path)
		require.NoError(t, getErr)
		_ = resp.Body.Close()
		assert.GreaterOrEqual(t, resp.StatusCode, http.StatusBadRequest, path)
	}
}
