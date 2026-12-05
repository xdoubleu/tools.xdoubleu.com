package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	observabilityv1 "tools.xdoubleu.com/gen/observability/v1"
	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/kit/httpclient"
	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/models"
	"tools.xdoubleu.com/internal/platform/github"
	"tools.xdoubleu.com/internal/platform/oauthconn"
	"tools.xdoubleu.com/internal/platform/sentryapi"
)

func stubTok(token string) oauthconn.TokenFunc {
	return func(context.Context) (string, error) {
		if token == "" {
			return "", oauthconn.ErrNotConnected
		}
		return token, nil
	}
}

// stubConfigStore stands in for the OAuth connections repo.
type stubConfigStore struct {
	conn *models.OAuthConnection
	err  error
}

func (s stubConfigStore) Get(
	context.Context, models.OAuthProvider,
) (*oauth2.Token, *models.OAuthConnection, error) {
	return nil, s.conn, s.err
}

func testConfigJSON(t *testing.T, v any) stubConfigStore {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return stubConfigStore{
		conn: &models.OAuthConnection{Config: raw}, //nolint:exhaustruct // test fixture
		err:  nil,
	}
}

func configNotConnected() stubConfigStore {
	//nolint:exhaustruct // conn intentionally nil: simulates "not connected"
	return stubConfigStore{err: database.ErrResourceNotFound}
}

// jsonServer starts an httptest server returning status/body, with fast
// retries.
func jsonServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	httpclient.SetBackoffBase(time.Millisecond)
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
	t.Cleanup(srv.Close)
	return srv
}

// withoutMonitoredRepos makes the failing-PR paths use the admin-picked
// GitHub repo, as before any repo is registered on the board.
func withoutMonitoredRepos(t *testing.T) {
	t.Helper()
	prev := testApp.repoSignals
	testApp.repoSignals = nil
	t.Cleanup(func() { testApp.repoSignals = prev })
}

// --- Failing pull requests ---

func TestObservabilityGetFailingPullRequests_AsAdmin(t *testing.T) {
	withoutMonitoredRepos(t)
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/repos/o/r/pulls":
				_, _ = w.Write([]byte(`[
					{"number":3,"title":"Broken","html_url":"u",
					 "updated_at":"2026-07-01T00:00:00Z",
					 "user":{"login":"alice"},"head":{"sha":"sha1"},
					 "labels":[{"name":"dependencies"}]}
				]`))
			case "/repos/o/r/commits/sha1/check-runs":
				_, _ = w.Write([]byte(`{"check_runs":[
					{"name":"ci-pass","status":"completed","conclusion":"failure",
					 "html_url":"u"}
				]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	t.Cleanup(srv.Close)
	github.SetBaseURL(srv.URL)
	t.Cleanup(func() { github.SetBaseURL("https://api.github.com") })
	testApp.githubClient = github.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		testConfigJSON(t, map[string]string{"repo": "o/r"}),
	)

	resp, err := callFailingPullRequests(t)
	require.NoError(t, err)
	assert.True(t, resp.Configured)
	require.Len(t, resp.PullRequests, 1)
	assert.Equal(t, int64(3), resp.PullRequests[0].Number)
	assert.Equal(t, "alice", resp.PullRequests[0].Author)
	require.Len(t, resp.PullRequests[0].FailingChecks, 1)
	assert.Equal(t, int32(1), resp.FailingCount)
}

func TestObservabilityGetFailingPullRequests_NotConfigured(t *testing.T) {
	withoutMonitoredRepos(t)
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	testApp.githubClient = github.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		configNotConnected(),
	)

	resp, err := callFailingPullRequests(t)
	require.NoError(t, err)
	assert.False(t, resp.Configured)
	assert.Empty(t, resp.PullRequests)
}

func TestObservabilityGetFailingPullRequests_UpstreamError(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := jsonServer(t, http.StatusInternalServerError, ``)
	github.SetBaseURL(srv.URL)
	t.Cleanup(func() { github.SetBaseURL("https://api.github.com") })
	testApp.githubClient = github.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		testConfigJSON(t, map[string]string{"repo": "o/r"}),
	)

	resp, err := callFailingPullRequests(t)
	require.NoError(t, err) // degraded, never a failed response
	assert.True(t, resp.Configured)
	assert.Empty(t, resp.PullRequests)
}

func TestObservabilityGetFailingPullRequests_NonAdmin(t *testing.T) {
	demoteToUser(t)
	_, err := callFailingPullRequests(t)
	requirePermissionDenied(t, err)
}

func callFailingPullRequests(
	t *testing.T,
) (*observabilityv1.GetFailingPullRequestsResponse, error) {
	t.Helper()
	req := &observabilityv1.GetFailingPullRequestsRequest{}
	return observabilityClient(
		t,
	).GetFailingPullRequests(withCookies(context.Background(), accessToken), req)
}

// --- Workflow runs ---

func TestObservabilityGetWorkflowRuns_AsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Query().Get("event") {
			case "pull_request":
				_, _ = w.Write([]byte(`{"workflow_runs":[
					{"id":1,"name":"CI","event":"pull_request","head_branch":"feat",
					 "status":"completed","conclusion":"success","html_url":"u1",
					 "run_started_at":"2026-07-01T10:00:00Z",
					 "updated_at":"2026-07-01T10:05:00Z"}
				]}`))
			case "push":
				_, _ = w.Write([]byte(`{"workflow_runs":[]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	t.Cleanup(srv.Close)
	github.SetBaseURL(srv.URL)
	t.Cleanup(func() { github.SetBaseURL("https://api.github.com") })
	testApp.githubClient = github.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		testConfigJSON(t, map[string]string{"repo": "o/r"}),
	)

	resp, err := callWorkflowRuns(t)
	require.NoError(t, err)
	assert.True(t, resp.Configured)
	require.Len(t, resp.Runs, 1)
	assert.Equal(t, "pull_request", resp.Runs[0].Event)
	assert.Equal(t, int64(5*60*1000), resp.Runs[0].DurationMs)
}

func TestObservabilityGetWorkflowRuns_MainFailureIncludesFailedJobs(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.URL.Path == "/repos/o/r/actions/runs/2/jobs":
				_, _ = w.Write([]byte(`{"jobs":[
					{"name":"Deploy to Hetzner via Kamal","status":"completed",
					 "conclusion":"failure","started_at":"2026-07-01T10:00:00Z",
					 "completed_at":"2026-07-01T10:01:00Z"},
					{"name":"changes","status":"completed","conclusion":"success",
					 "started_at":"2026-07-01T09:59:00Z",
					 "completed_at":"2026-07-01T09:59:30Z"}
				]}`))
			case r.URL.Query().Get("event") == "pull_request":
				_, _ = w.Write([]byte(`{"workflow_runs":[]}`))
			case r.URL.Query().Get("event") == "push":
				_, _ = w.Write([]byte(`{"workflow_runs":[
					{"id":2,"name":"Main Workflow","event":"push","head_branch":"main",
					 "status":"completed","conclusion":"failure","html_url":"u2",
					 "run_started_at":"2026-07-01T10:00:00Z",
					 "updated_at":"2026-07-01T10:01:00Z"},
					{"id":3,"name":"Main Workflow","event":"push","head_branch":"other",
					 "status":"completed","conclusion":"failure","html_url":"u3",
					 "run_started_at":"2026-07-01T09:00:00Z",
					 "updated_at":"2026-07-01T09:01:00Z"},
					{"id":4,"name":"Main Workflow","event":"push","head_branch":"main",
					 "status":"completed","conclusion":"success","html_url":"u4",
					 "run_started_at":"2026-07-01T08:00:00Z",
					 "updated_at":"2026-07-01T08:01:00Z"}
				]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	t.Cleanup(srv.Close)
	github.SetBaseURL(srv.URL)
	t.Cleanup(func() { github.SetBaseURL("https://api.github.com") })
	testApp.githubClient = github.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		testConfigJSON(t, map[string]string{"repo": "o/r"}),
	)

	resp, err := callWorkflowRuns(t)
	require.NoError(t, err)
	byID := make(map[int64]*observabilityv1.WorkflowRun, len(resp.Runs))
	for _, run := range resp.Runs {
		byID[run.Id] = run
	}
	require.Len(t, resp.Runs, 3)
	assert.Empty(t, byID[3].FailedJobs, "non-main branch must not report failed jobs")
	assert.Empty(t, byID[4].FailedJobs, "non-failing run must not report failed jobs")
	assert.Equal(t, []string{"Deploy to Hetzner via Kamal"}, byID[2].FailedJobs)
}

func TestObservabilityGetWorkflowRuns_MainFailureJobsFetchError(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	httpclient.SetBackoffBase(time.Millisecond)
	t.Cleanup(func() { httpclient.SetBackoffBase(0) })

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/repos/o/r/actions/runs/2/jobs":
				w.WriteHeader(http.StatusInternalServerError)
			case r.URL.Query().Get("event") == "pull_request":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"workflow_runs":[]}`))
			case r.URL.Query().Get("event") == "push":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"workflow_runs":[
					{"id":2,"name":"Main Workflow","event":"push","head_branch":"main",
					 "status":"completed","conclusion":"failure","html_url":"u2",
					 "run_started_at":"2026-07-01T10:00:00Z",
					 "updated_at":"2026-07-01T10:01:00Z"}
				]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	t.Cleanup(srv.Close)
	github.SetBaseURL(srv.URL)
	t.Cleanup(func() { github.SetBaseURL("https://api.github.com") })
	testApp.githubClient = github.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		testConfigJSON(t, map[string]string{"repo": "o/r"}),
	)

	resp, err := callWorkflowRuns(t)
	require.NoError(t, err)
	require.Len(t, resp.Runs, 1)
	assert.Empty(t, resp.Runs[0].FailedJobs)
}

func TestObservabilityGetWorkflowRuns_NotConfigured(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	testApp.githubClient = github.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		configNotConnected(),
	)

	resp, err := callWorkflowRuns(t)
	require.NoError(t, err)
	assert.False(t, resp.Configured)
	assert.Empty(t, resp.Runs)
}

func TestObservabilityGetWorkflowRuns_UpstreamError(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := jsonServer(t, http.StatusInternalServerError, ``)
	github.SetBaseURL(srv.URL)
	t.Cleanup(func() { github.SetBaseURL("https://api.github.com") })
	testApp.githubClient = github.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		testConfigJSON(t, map[string]string{"repo": "o/r"}),
	)

	resp, err := callWorkflowRuns(t)
	require.NoError(t, err) // degraded, never a failed response
	assert.True(t, resp.Configured)
	assert.Empty(t, resp.Runs)
}

func TestObservabilityGetWorkflowRuns_NonAdmin(t *testing.T) {
	demoteToUser(t)
	_, err := callWorkflowRuns(t)
	requirePermissionDenied(t, err)
}

func callWorkflowRuns(
	t *testing.T,
) (*observabilityv1.GetWorkflowRunsResponse, error) {
	t.Helper()
	req := &observabilityv1.GetWorkflowRunsRequest{}
	return observabilityClient(
		t,
	).GetWorkflowRuns(withCookies(context.Background(), accessToken), req)
}

func TestObservabilityGetWorkflowRunLogs_AsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/o/r/actions/runs/9/jobs":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"jobs":[
					{"id":5,"name":"lint","status":"completed","conclusion":"failure"}
				]}`))
			case "/repos/o/r/actions/jobs/5/logs":
				_, _ = w.Write([]byte("\x1b[31mFAIL\x1b[0m\n"))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	t.Cleanup(srv.Close)
	github.SetBaseURL(srv.URL)
	t.Cleanup(func() { github.SetBaseURL("https://api.github.com") })
	testApp.githubClient = github.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		testConfigJSON(t, map[string]string{"repo": "o/r"}),
	)

	resp, err := callWorkflowRunLogs(t, 9)
	require.NoError(t, err)
	require.Len(t, resp.Jobs, 1)
	assert.Equal(t, "FAIL", resp.Jobs[0].Log)
}

func TestObservabilityGetWorkflowRunLogs_NoTarget(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	_, err := callWorkflowRunLogs(t, 0)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestObservabilityGetWorkflowRunLogs_NonAdmin(t *testing.T) {
	demoteToUser(t)
	_, err := callWorkflowRunLogs(t, 9)
	requirePermissionDenied(t, err)
}

func callWorkflowRunLogs(
	t *testing.T, runID int64,
) (*observabilityv1.GetWorkflowRunLogsResponse, error) {
	t.Helper()
	req := &observabilityv1.GetWorkflowRunLogsRequest{RunId: runID}
	return observabilityClient(
		t,
	).GetWorkflowRunLogs(withCookies(context.Background(), accessToken), req)
}

// --- Security alerts ---

func TestObservabilityGetSecurityAlerts_AsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/repos/o/r/dependabot/alerts":
				_, _ = w.Write([]byte(`[
					{"number":83,"html_url":"u",
					 "created_at":"2026-08-19T16:34:44Z",
					 "dependency":{"package":{"name":"otel","ecosystem":"go"}},
					 "security_advisory":{"summary":"unbounded body read"},
					 "security_vulnerability":{"severity":"medium"}}
				]`))
			case "/repos/o/r/code-scanning/alerts":
				_, _ = w.Write([]byte(`[
					{"number":12,"html_url":"u2",
					 "created_at":"2026-08-20T10:00:00Z",
					 "rule":{"id":"go/sql-injection","description":"SQL injection",
					         "security_severity_level":"high"},
					 "most_recent_instance":{"location":{"path":"api/foo.go","start_line":42}}}
				]`))
			case "/repos/o/r/secret-scanning/alerts":
				_, _ = w.Write([]byte(`[
					{"number":7,"html_url":"u3",
					 "created_at":"2026-08-21T08:00:00Z",
					 "secret_type_display_name":"AWS Access Key"}
				]`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	t.Cleanup(srv.Close)
	github.SetBaseURL(srv.URL)
	t.Cleanup(func() { github.SetBaseURL("https://api.github.com") })
	testApp.githubClient = github.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		testConfigJSON(t, map[string]string{"repo": "o/r"}),
	)

	resp, err := callSecurityAlerts(t)
	require.NoError(t, err)
	assert.True(t, resp.Configured)
	require.Len(t, resp.Alerts, 3)
	assert.Equal(t, int64(83), resp.Alerts[0].Number)
	assert.Equal(t, "otel", resp.Alerts[0].PackageName)
	assert.Equal(t, "medium", resp.Alerts[0].Severity)
	assert.Equal(
		t,
		observabilityv1.SecurityAlertType_SECURITY_ALERT_TYPE_DEPENDABOT,
		resp.Alerts[0].AlertType,
	)

	assert.Equal(t, int64(12), resp.Alerts[1].Number)
	assert.Equal(t, "go/sql-injection", resp.Alerts[1].RuleId)
	assert.Equal(t, "api/foo.go", resp.Alerts[1].FilePath)
	assert.Equal(t, int32(42), resp.Alerts[1].Line)
	assert.Equal(
		t,
		observabilityv1.SecurityAlertType_SECURITY_ALERT_TYPE_CODE_SCANNING,
		resp.Alerts[1].AlertType,
	)
	assert.Equal(t, int64(7), resp.Alerts[2].Number)
	assert.Equal(t, "AWS Access Key", resp.Alerts[2].SecretType)
	assert.Equal(
		t,
		observabilityv1.SecurityAlertType_SECURITY_ALERT_TYPE_SECRET_SCANNING,
		resp.Alerts[2].AlertType,
	)
	assert.Equal(t, int32(3), resp.AlertCount)
}

func TestObservabilityGetSecurityAlerts_NotConfigured(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	testApp.githubClient = github.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		configNotConnected(),
	)

	resp, err := callSecurityAlerts(t)
	require.NoError(t, err)
	assert.False(t, resp.Configured)
	assert.Empty(t, resp.Alerts)
}

func TestObservabilityGetSecurityAlerts_UpstreamError(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := jsonServer(t, http.StatusInternalServerError, ``)
	github.SetBaseURL(srv.URL)
	t.Cleanup(func() { github.SetBaseURL("https://api.github.com") })
	testApp.githubClient = github.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		testConfigJSON(t, map[string]string{"repo": "o/r"}),
	)

	resp, err := callSecurityAlerts(t)
	require.NoError(t, err) // degraded, never a failed response
	assert.True(t, resp.Configured)
	assert.Empty(t, resp.Alerts)
}

func TestObservabilityGetSecurityAlerts_NonAdmin(t *testing.T) {
	demoteToUser(t)
	_, err := callSecurityAlerts(t)
	requirePermissionDenied(t, err)
}

func callSecurityAlerts(
	t *testing.T,
) (*observabilityv1.GetSecurityAlertsResponse, error) {
	t.Helper()
	req := &observabilityv1.GetSecurityAlertsRequest{}
	return observabilityClient(
		t,
	).GetSecurityAlerts(withCookies(context.Background(), accessToken), req)
}

// --- Sentry ---

func TestObservabilityGetSentryIssues_AsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := jsonServer(t, http.StatusOK, `[
		{"id":"42","title":"boom","culprit":"main.go","permalink":"pl",
		 "count":"9","lastSeen":"2026-07-10T00:00:00Z","level":"error"}
	]`)
	sentryapi.SetBaseURL(srv.URL)
	t.Cleanup(func() { sentryapi.SetBaseURL("https://sentry.io") })
	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(), stubTok("tok"),
		testConfigJSON(t, map[string]any{"org": "org", "projects": []string{"proj"}}),
	)

	resp, err := callSentry(t)
	require.NoError(t, err)
	assert.True(t, resp.Configured)
	require.Len(t, resp.Issues, 1)
	assert.Equal(t, "42", resp.Issues[0].Id)
	assert.Equal(t, int64(9), resp.Issues[0].Count)
	assert.Equal(t, int32(1), resp.UnresolvedCount)
}

func TestObservabilityGetSentryIssues_NotConfigured(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		configNotConnected(),
	)

	resp, err := callSentry(t)
	require.NoError(t, err)
	assert.False(t, resp.Configured)
	assert.Empty(t, resp.Issues)
}

func TestObservabilityGetSentryIssues_NonAdmin(t *testing.T) {
	demoteToUser(t)
	_, err := callSentry(t)
	requirePermissionDenied(t, err)
}

func callSentry(
	t *testing.T,
) (*observabilityv1.GetSentryIssuesResponse, error) {
	t.Helper()
	req := &observabilityv1.GetSentryIssuesRequest{}
	return observabilityClient(
		t,
	).GetSentryIssues(withCookies(context.Background(), accessToken), req)
}

func TestObservabilityGetSentryIssueEvent_AsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := jsonServer(t, http.StatusOK, `{
		"eventID":"e1","title":"N+1 Query","dateCreated":"2026-10-17T07:00:00Z",
		"entries":[{"type":"spans","data":[
			{"span_id":"a","op":"db.query","description":"SELECT 1",
			 "start_timestamp":10.0,"timestamp":10.5}]}],
		"occurrence":{"evidenceData":{"offenderSpanIds":["a"]}}
	}`)
	sentryapi.SetBaseURL(srv.URL)
	t.Cleanup(func() { sentryapi.SetBaseURL("https://sentry.io") })
	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(), stubTok("tok"),
		testConfigJSON(t, map[string]any{"org": "org", "projects": []string{"proj"}}),
	)

	resp, err := callSentryIssueEvent(t)
	require.NoError(t, err)
	assert.Equal(t, "e1", resp.EventId)
	require.Len(t, resp.Spans, 1)
	assert.Equal(t, "SELECT 1", resp.Spans[0].Description)
	assert.True(t, resp.Spans[0].Offender)
}

func TestObservabilityGetSentryIssueEvent_UpstreamError(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := jsonServer(t, http.StatusInternalServerError, ``)
	sentryapi.SetBaseURL(srv.URL)
	t.Cleanup(func() { sentryapi.SetBaseURL("https://sentry.io") })
	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(), stubTok("tok"),
		testConfigJSON(t, map[string]any{"org": "org", "projects": []string{"proj"}}),
	)

	_, err := callSentryIssueEvent(t)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
}

func TestObservabilityGetSentryIssueEvent_NotConfigured(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(), stubTok("tok"), configNotConnected(),
	)

	_, err := callSentryIssueEvent(t)
	require.Error(t, err)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
}

func TestObservabilityGetSentryIssueEvent_NonAdmin(t *testing.T) {
	demoteToUser(t)
	_, err := callSentryIssueEvent(t)
	requirePermissionDenied(t, err)
}

func callSentryIssueEvent(
	t *testing.T,
) (*observabilityv1.GetSentryIssueEventResponse, error) {
	t.Helper()
	req := &observabilityv1.GetSentryIssueEventRequest{IssueId: "42"}
	return observabilityClient(
		t,
	).GetSentryIssueEvent(withCookies(context.Background(), accessToken), req)
}

func TestObservabilityResolveSentryIssue_AsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	var gotMethod, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			_, _ = w.Write([]byte(`{"id":"42","status":"resolved"}`))
		}))
	t.Cleanup(srv.Close)
	sentryapi.SetBaseURL(srv.URL)
	t.Cleanup(func() { sentryapi.SetBaseURL("https://sentry.io") })
	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(), stubTok("tok"),
		testConfigJSON(t, map[string]any{"org": "org", "projects": []string{"proj"}}),
	)

	resp, err := callResolveSentryIssue(t)
	require.NoError(t, err)
	assert.Equal(t, "42", resp.GetIssueId())
	assert.Equal(t, "resolved", resp.GetStatus())
	assert.Equal(t, http.MethodPut, gotMethod)
	assert.True(t, strings.HasSuffix(gotPath, "/api/0/organizations/org/issues/42/"))
}

func TestObservabilityResolveSentryIssue_UpstreamError(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	srv := jsonServer(t, http.StatusInternalServerError, ``)
	sentryapi.SetBaseURL(srv.URL)
	t.Cleanup(func() { sentryapi.SetBaseURL("https://sentry.io") })
	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(), stubTok("tok"),
		testConfigJSON(t, map[string]any{"org": "org", "projects": []string{"proj"}}),
	)

	_, err := callResolveSentryIssue(t)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
}

func TestObservabilityResolveSentryIssue_NotConfigured(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(),
		stubTok("tok"),
		configNotConnected(),
	)

	_, err := callResolveSentryIssue(t)
	require.Error(t, err)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
}

func TestObservabilityResolveSentryIssue_ReauthRequired(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	// A stale scope (ErrNotConnected with a stored row) must surface as
	// CodeUnauthenticated.
	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(),
		stubTok(""),
		testConfigJSON(t, map[string]any{"org": "org", "projects": []string{"proj"}}),
	)

	_, err := callResolveSentryIssue(t)
	require.Error(t, err)
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestObservabilityResolveSentryIssue_NonAdmin(t *testing.T) {
	demoteToUser(t)
	_, err := callResolveSentryIssue(t)
	requirePermissionDenied(t, err)
}

func callResolveSentryIssue(
	t *testing.T,
) (*observabilityv1.ResolveSentryIssueResponse, error) {
	t.Helper()
	req := &observabilityv1.ResolveSentryIssueRequest{
		IssueId: "42",
	}
	return observabilityClient(
		t,
	).ResolveSentryIssue(withCookies(context.Background(), accessToken), req)
}

// --- Health overview (mixed states) ---

func TestObservabilityGetHealthOverview_AsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	// A failing Sentry section degrades independently.
	se := jsonServer(t, http.StatusInternalServerError, ``)
	sentryapi.SetBaseURL(se.URL)
	t.Cleanup(func() { sentryapi.SetBaseURL("https://sentry.io") })
	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(), stubTok("tok"),
		testConfigJSON(t, map[string]any{"org": "org", "projects": []string{"proj"}}),
	)

	req := &observabilityv1.GetHealthOverviewRequest{}
	resp, err := observabilityClient(
		t,
	).GetHealthOverview(withCookies(context.Background(), accessToken), req)
	require.NoError(t, err)
	assert.True(t, resp.Sentry.Configured) // configured, upstream failed
	assert.Empty(t, resp.Sentry.Issues)
}

func TestObservabilityGetHealthOverview_NonAdmin(t *testing.T) {
	demoteToUser(t)
	req := &observabilityv1.GetHealthOverviewRequest{}
	_, err := observabilityClient(
		t,
	).GetHealthOverview(withCookies(context.Background(), accessToken), req)
	requirePermissionDenied(t, err)
}

// --- Slow transactions ---

func clearTransactionLatencyDaily(t *testing.T) {
	t.Helper()
	_, err := testApp.db.Exec(
		context.Background(), "DELETE FROM global.transaction_latency_daily",
	)
	require.NoError(t, err)
}

func TestObservabilityGetSlowTransactions_AsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	clearTransactionLatencyDaily(t)

	srv := jsonServer(t, http.StatusOK, `{"data": [
		{"transaction":"GET /api/slow","project":"proj",
		 "p95(span.duration)":900,"count()":3},
		{"transaction":"GET /api/fast","project":"proj",
		 "p95(span.duration)":50,"count()":30}
	]}`)
	sentryapi.SetBaseURL(srv.URL)
	t.Cleanup(func() { sentryapi.SetBaseURL("https://sentry.io") })
	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(), stubTok("tok"),
		testConfigJSON(t, map[string]any{"org": "org", "projects": []string{"proj"}}),
	)

	resp, err := callSlowTransactions(t)
	require.NoError(t, err)
	assert.True(t, resp.Configured)
	require.Len(t, resp.Current, 2)
	assert.Equal(t, "GET /api/slow", resp.Current[0].Transaction, "slowest first")
	assert.Equal(t, "GET /api/fast", resp.Current[1].Transaction)
	assert.Empty(t, resp.Trending, "no history seeded yet")
}

func TestObservabilityGetSlowTransactions_NotConfiguredStillReportsTrending(
	t *testing.T,
) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	clearTransactionLatencyDaily(t)

	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(), stubTok("tok"), configNotConnected(),
	)

	now := time.Now()
	seedTransactionLatencyDay(t, now.Add(-3*24*time.Hour), "GET /api/regressed", 300)
	seedTransactionLatencyDay(t, now.Add(-10*24*time.Hour), "GET /api/regressed", 100)

	resp, err := callSlowTransactions(t)
	require.NoError(t, err)
	assert.False(t, resp.Configured)
	assert.Empty(t, resp.Current)
	require.Len(t, resp.Trending, 1,
		"trending must still be reported when Sentry itself is unconfigured")
	assert.Equal(t, "GET /api/regressed", resp.Trending[0].Transaction)
	assert.InEpsilon(t, 2.0, resp.Trending[0].PctChange, 0.001)
}

func TestObservabilityGetSlowTransactions_UpstreamError(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	clearTransactionLatencyDaily(t)

	srv := jsonServer(t, http.StatusInternalServerError, `{}`)
	sentryapi.SetBaseURL(srv.URL)
	t.Cleanup(func() { sentryapi.SetBaseURL("https://sentry.io") })
	testApp.sentryClient = sentryapi.New(
		logging.NewNopLogger(), stubTok("tok"),
		testConfigJSON(t, map[string]any{"org": "org", "projects": []string{"proj"}}),
	)

	_, err := callSlowTransactions(t)
	require.Error(t, err,
		"an upstream Sentry failure must surface as an error, not a quiet empty result")
}

func TestObservabilityGetSlowTransactions_NonAdmin(t *testing.T) {
	demoteToUser(t)
	_, err := callSlowTransactions(t)
	requirePermissionDenied(t, err)
}

func seedTransactionLatencyDay(
	t *testing.T,
	day time.Time,
	transaction string,
	p95Ms float64,
) {
	t.Helper()
	_, err := testApp.db.Exec(context.Background(), `
		INSERT INTO global.transaction_latency_daily
			(day, project, transaction_name, p95_duration_ms, request_count)
		VALUES ($1, 'proj', $2, $3, 100)
	`, day, transaction, p95Ms)
	require.NoError(t, err)
}

func callSlowTransactions(
	t *testing.T,
) (*observabilityv1.GetSlowTransactionsResponse, error) {
	t.Helper()
	req := &observabilityv1.GetSlowTransactionsRequest{}
	return observabilityClient(
		t,
	).GetSlowTransactions(withCookies(context.Background(), accessToken), req)
}

// --- Logs ---

func TestObservabilityGetLogs_AsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	_, err := testApp.db.Exec(
		context.Background(), "DELETE FROM global.log_entries",
	)
	require.NoError(t, err)
	_, err = testApp.db.Exec(context.Background(), `
		INSERT INTO global.log_entries (occurred_at, source, level, message)
		VALUES (now(), 'api', 'info', 'hello from a test')
	`)
	require.NoError(t, err)

	req := &observabilityv1.GetLogsRequest{}
	resp, err := observabilityClient(
		t,
	).GetLogs(withCookies(context.Background(), accessToken), req)
	require.NoError(t, err)
	require.Len(t, resp.Entries, 1)
	assert.Equal(t, "hello from a test", resp.Entries[0].Message)
}

func TestObservabilityGetLogs_Filters(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })
	_, err := testApp.db.Exec(
		context.Background(), "DELETE FROM global.log_entries",
	)
	require.NoError(t, err)
	_, err = testApp.db.Exec(context.Background(), `
		INSERT INTO global.log_entries (occurred_at, source, level, message, attrs)
		VALUES
		  (now() - interval '2 hours', 'api', 'ERROR', 'old', '{"path":"/kobo"}'),
		  (now() - interval '1 minute', 'api', 'ERROR', 'recent', '{"path":"/kobo"}'),
		  (now() - interval '2 hours', 'api', 'INFO', 'quiet', '{"path":"/kobo"}'),
		  (now() - interval '2 hours', 'api', 'ERROR', 'other', '{"path":"/metrics"}')
	`)
	require.NoError(t, err)

	req := &observabilityv1.GetLogsRequest{
		MinLevel: "WARN",
		Until:    time.Now().Add(-time.Hour).Format(time.RFC3339),
		Contains: "/kobo",
	}
	resp, err := observabilityClient(
		t,
	).GetLogs(withCookies(context.Background(), accessToken), req)
	require.NoError(t, err)
	require.Len(t, resp.Entries, 1)
	assert.Equal(t, "old", resp.Entries[0].Message)
}

func TestObservabilityGetLogs_InvalidArgument(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	for name, msg := range map[string]*observabilityv1.GetLogsRequest{
		"since":     {Since: "yesterday"},
		"until":     {Until: "2026-13-01"},
		"min_level": {MinLevel: "fatal"},
	} {
		t.Run(name, func(t *testing.T) {
			req := msg
			_, err := observabilityClient(
				t,
			).GetLogs(withCookies(context.Background(), accessToken), req)
			require.Error(t, err)
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
		})
	}
}

func TestObservabilityGetLogs_NonAdmin(t *testing.T) {
	demoteToUser(t)
	req := &observabilityv1.GetLogsRequest{}
	_, err := observabilityClient(
		t,
	).GetLogs(withCookies(context.Background(), accessToken), req)
	requirePermissionDenied(t, err)
}
