package github_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"tools.xdoubleu.com/common/api/clients/github"
	"tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/httpclient"
	"tools.xdoubleu.com/common/api/kit/logging"
	"tools.xdoubleu.com/common/api/oauthconn"
)

const (
	realBaseURL = "https://api.github.com"
	testRepo    = "xdoubleu/tools.xdoubleu.com"
)

func stubToken(token string) oauthconn.TokenFunc {
	return func(context.Context) (string, error) { return token, nil }
}

func stubNotConnected() oauthconn.TokenFunc {
	return func(context.Context) (string, error) { return "", oauthconn.ErrNotConnected }
}

type stubConfigStore struct {
	conn *domain.OAuthConnection
	err  error
}

func (s stubConfigStore) Get(
	context.Context, domain.OAuthProvider,
) (*oauth2.Token, *domain.OAuthConnection, error) {
	return nil, s.conn, s.err
}

func configWithRepo(repo string) stubConfigStore {
	return stubConfigStore{
		conn: &domain.OAuthConnection{ //nolint:exhaustruct // test fixture
			Config: json.RawMessage(fmt.Sprintf(`{"repo":%q}`, repo)),
		},
		err: nil,
	}
}

func configNotConnected() stubConfigStore {
	//nolint:exhaustruct // conn intentionally nil: simulates "not connected"
	return stubConfigStore{err: database.ErrResourceNotFound}
}

func TestMain(m *testing.M) {
	httpclient.SetBackoffBase(time.Millisecond)
	os.Exit(m.Run())
}

// buildServer points baseURL at an httptest server; the func restores it.
func buildServer(handler http.Handler) func() {
	srv := httptest.NewServer(handler)
	github.SetBaseURL(srv.URL)
	return func() {
		srv.Close()
		github.SetBaseURL(realBaseURL)
	}
}

func newClient() github.Client {
	return github.New(
		logging.NewNopLogger(),
		stubToken("token"),
		configWithRepo(testRepo),
	)
}

func TestListFailingPullRequests_ReturnsOnlyDependencyPRsWithFailingChecks(
	t *testing.T,
) {
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/repos/" + testRepo + "/pulls":
				_, _ = w.Write([]byte(`[
					{"number":1,"title":"Bump foo","html_url":"https://gh/pr/1",
					 "updated_at":"2026-07-01T10:00:00Z",
					 "user":{"login":"renovate[bot]"},"head":{"sha":"sha1"},
					 "labels":[{"name":"dependencies"}]},
					{"number":2,"title":"Add feature","html_url":"https://gh/pr/2",
					 "updated_at":"2026-07-02T10:00:00Z",
					 "user":{"login":"bob"},"head":{"sha":"sha2"}},
					{"number":3,"title":"Fix bug","html_url":"https://gh/pr/3",
					 "updated_at":"2026-07-03T10:00:00Z",
					 "user":{"login":"alice"},"head":{"sha":"sha3"}}
				]`))
			case "/repos/" + testRepo + "/commits/sha1/check-runs":
				_, _ = w.Write([]byte(`{"check_runs":[
					{"name":"ci-pass","status":"completed","conclusion":"failure",
					 "html_url":"https://gh/checks/1"}
				]}`))
			case "/repos/" + testRepo + "/commits/sha2/check-runs":
				_, _ = w.Write([]byte(`{"check_runs":[
					{"name":"ci-pass","status":"completed","conclusion":"success",
					 "html_url":"https://gh/checks/2"}
				]}`))
			case "/repos/" + testRepo + "/commits/sha3/check-runs":
				_, _ = w.Write([]byte(`{"check_runs":[
					{"name":"ci-pass","status":"completed","conclusion":"failure",
					 "html_url":"https://gh/checks/3"}
				]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	defer cleanup()

	prs, err := newClient().ListFailingPullRequests(context.Background())
	require.NoError(t, err)
	require.Len(t, prs, 1)
	assert.Equal(t, int64(1), prs[0].Number)
	assert.Equal(t, "Bump foo", prs[0].Title)
	assert.Equal(t, "renovate[bot]", prs[0].Author)
	require.Len(t, prs[0].FailingChecks, 1)
	assert.Equal(t, "ci-pass", prs[0].FailingChecks[0].Name)
	assert.Equal(t, "failure", prs[0].FailingChecks[0].Conclusion)
}

func TestListFailingPullRequests_CapturesLabelsAndHeadSHA(t *testing.T) {
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/repos/" + testRepo + "/pulls":
				_, _ = w.Write([]byte(`[
					{"number":1,"title":"Bump foo","html_url":"https://gh/pr/1",
					 "updated_at":"2026-07-01T10:00:00Z",
					 "user":{"login":"renovate[bot]"},"head":{"sha":"sha1"},
					 "labels":[{"name":"dependencies"},{"name":"go"}]}
				]`))
			case "/repos/" + testRepo + "/commits/sha1/check-runs":
				_, _ = w.Write([]byte(`{"check_runs":[
					{"name":"ci-pass","status":"completed","conclusion":"failure",
					 "html_url":"https://gh/checks/1"}
				]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	defer cleanup()

	prs, err := newClient().ListFailingPullRequests(context.Background())
	require.NoError(t, err)
	require.Len(t, prs, 1)
	assert.Equal(t, "sha1", prs[0].HeadSHA)
	assert.Equal(t, []string{"dependencies", "go"}, prs[0].Labels)
	assert.True(t, prs[0].HasLabel("dependencies"))
	assert.False(t, prs[0].HasLabel("bug"))
}

func TestListFailingPullRequests_CheckRunsUpstreamError(t *testing.T) {
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/repos/" + testRepo + "/pulls":
				_, _ = w.Write([]byte(`[
					{"number":1,"title":"Fix bug","html_url":"u",
					 "updated_at":"2026-07-01T10:00:00Z",
					 "user":{"login":"alice"},
					 "head":{"sha":"sha1","ref":"claude/fix-bug"}}
				]`))
			default:
				w.WriteHeader(http.StatusUnauthorized)
			}
		}))
	defer cleanup()

	_, err := newClient().ListFailingPullRequests(context.Background())
	require.Error(t, err)
}

func TestListFailingPullRequests_TokenLookupError(t *testing.T) {
	c := github.New(
		logging.NewNopLogger(),
		func(context.Context) (string, error) { return "", assert.AnError },
		configWithRepo(testRepo),
	)
	_, err := c.ListFailingPullRequests(context.Background())
	require.ErrorIs(t, err, assert.AnError)
}

func TestListFailingPullRequests_SkipsInProgressChecks(t *testing.T) {
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/repos/" + testRepo + "/pulls":
				_, _ = w.Write([]byte(`[
					{"number":1,"title":"WIP","html_url":"u","updated_at":"2026-07-01T10:00:00Z",
					 "user":{"login":"alice"},"head":{"sha":"sha1"}}
				]`))
			case "/repos/" + testRepo + "/commits/sha1/check-runs":
				_, _ = w.Write([]byte(`{"check_runs":[
					{"name":"ci","status":"in_progress","conclusion":"",
					 "html_url":"u"}
				]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	defer cleanup()

	prs, err := newClient().ListFailingPullRequests(context.Background())
	require.NoError(t, err)
	assert.Empty(t, prs)
}

func TestListFailingPullRequests_NotConfigured_NoConnection(t *testing.T) {
	c := github.New(logging.NewNopLogger(), stubToken("token"), configNotConnected())
	_, err := c.ListFailingPullRequests(context.Background())
	require.ErrorIs(t, err, github.ErrNotConfigured)
}

func TestListFailingPullRequests_NotConfigured_NotConnected(t *testing.T) {
	called := false
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))
	defer cleanup()

	c := github.New(
		logging.NewNopLogger(),
		stubNotConnected(),
		configWithRepo(testRepo),
	)
	_, err := c.ListFailingPullRequests(context.Background())
	require.ErrorIs(t, err, github.ErrNotConfigured)
	assert.False(t, called, "must not hit the API when unconfigured")
}

func TestListFailingPullRequests_CachesResult(t *testing.T) {
	requests := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			requests++
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/repos/"+testRepo+"/pulls" {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}))
	defer cleanup()

	c := newClient()
	_, err := c.ListFailingPullRequests(context.Background())
	require.NoError(t, err)
	_, err = c.ListFailingPullRequests(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, requests, "second call must be served from cache")
}

func TestListFailingPullRequests_ServerError_Retries(t *testing.T) {
	attempts := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			attempts++
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
	defer cleanup()

	_, err := newClient().ListFailingPullRequests(context.Background())
	require.Error(t, err)
	assert.Equal(t, 4, attempts, "5xx must retry up to maxAttempts")
}

func TestIsTransientAPIError_Timeout(t *testing.T) {
	cleanup := buildServer(http.HandlerFunc(
		func(_ http.ResponseWriter, _ *http.Request) {
			time.Sleep(50 * time.Millisecond)
		}))
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Millisecond)
	defer cancel()

	_, err := newClient().ListFailingPullRequests(ctx)
	require.Error(t, err)
	assert.True(t, github.IsTransientAPIError(err))
}

// TestIsTransientAPIError_ServerErrorExhaustedRetries asserts a retry-exhausted
// upstream 5xx is transient (logged at Warn, not Sentry) after all 4 retries.
func TestIsTransientAPIError_ServerErrorExhaustedRetries(t *testing.T) {
	attempts := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			attempts++
			w.WriteHeader(http.StatusBadGateway)
		}))
	defer cleanup()

	_, err := newClient().ListFailingPullRequests(context.Background())
	require.Error(t, err)
	assert.Equal(t, 4, attempts, "5xx must retry up to maxAttempts")
	assert.True(t, github.IsTransientAPIError(err))
	assert.Contains(t, err.Error(), "github API returned 502")
}

// TestIsTransientAPIError_DNSError asserts a DNS lookup failure — the shape
// seen in production as `*url.Error` wrapping Docker's flaky 127.0.0.11
// resolver — is transient (logged at Warn, not Sentry).
func TestIsTransientAPIError_DNSError(t *testing.T) {
	dnsErr := &net.DNSError{ //nolint:exhaustruct // irrelevant fields left zero
		Err:  "server misbehaving",
		Name: "api.github.com",
	}
	opErr := &net.OpError{ //nolint:exhaustruct // Source/Addr left zero
		Op:  "dial",
		Net: "tcp",
		Err: dnsErr,
	}
	err := &url.Error{Op: "Get", URL: realBaseURL, Err: opErr}

	assert.True(t, github.IsTransientAPIError(err))
}

// TestIsTransientAPIError_URLErrorTimeout asserts a *url.Error whose wrapped
// net.Error reports Timeout() is transient via that branch, not the DNS one.
func TestIsTransientAPIError_URLErrorTimeout(t *testing.T) {
	dnsErr := &net.DNSError{ //nolint:exhaustruct // other fields irrelevant
		Err:       "i/o timeout",
		IsTimeout: true,
	}
	err := &url.Error{Op: "Get", URL: realBaseURL, Err: dnsErr}

	assert.True(t, github.IsTransientAPIError(err))
}

func TestListSecurityAlerts_ReturnsAlerts(t *testing.T) {
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/repos/" + testRepo + "/dependabot/alerts":
				_, _ = w.Write([]byte(`[
					{"number":83,"html_url":"https://gh/security/dependabot/83",
					 "created_at":"2026-08-19T16:34:44Z",
					 "dependency":{"package":{"name":"otel","ecosystem":"go"}},
					 "security_advisory":{"summary":"unbounded body read",
					                      "ghsa_id":"GHSA-xxxx-yyyy-zzzz"},
					 "security_vulnerability":{"severity":"medium",
					   "first_patched_version":{"identifier":"1.9.0"}}}
				]`))
			case "/repos/" + testRepo + "/code-scanning/alerts":
				_, _ = w.Write([]byte(`[
					{"number":12,"html_url":"https://gh/security/code-scanning/12",
					 "created_at":"2026-08-20T10:00:00Z",
					 "rule":{"id":"go/sql-injection","description":"SQL injection",
					         "security_severity_level":"high"},
					 "most_recent_instance":{"location":{"path":"api/foo.go","start_line":42}}}
				]`))
			case "/repos/" + testRepo + "/secret-scanning/alerts":
				_, _ = w.Write([]byte(`[
					{"number":7,"html_url":"https://gh/security/secret-scanning/7",
					 "created_at":"2026-08-21T09:00:00Z",
					 "secret_type_display_name":"AWS Access Key"}
				]`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
	defer cleanup()

	alerts, err := newClient().ListSecurityAlerts(context.Background())
	require.NoError(t, err)
	require.Len(t, alerts, 3)

	dependabot := alerts[0]
	assert.Equal(t, github.SecurityAlertTypeDependabot, dependabot.Type)
	assert.Equal(t, int64(83), dependabot.Number)
	assert.Equal(t, "otel", dependabot.PackageName)
	assert.Equal(t, "go", dependabot.Ecosystem)
	assert.Equal(t, "medium", dependabot.Severity)
	assert.Equal(t, "unbounded body read", dependabot.Summary)
	assert.Equal(t, "GHSA-xxxx-yyyy-zzzz", dependabot.AdvisoryID)
	assert.Equal(t, "1.9.0", dependabot.FirstPatchedVersion)
	assert.Equal(t, "https://gh/security/dependabot/83", dependabot.URL)

	codeScanning := alerts[1]
	assert.Equal(t, github.SecurityAlertTypeCodeScanning, codeScanning.Type)
	assert.Equal(t, int64(12), codeScanning.Number)
	assert.Equal(t, "go/sql-injection", codeScanning.RuleID)
	assert.Equal(t, "SQL injection", codeScanning.Summary)
	assert.Equal(t, "high", codeScanning.Severity)
	assert.Equal(t, "api/foo.go", codeScanning.FilePath)
	assert.Equal(t, int64(42), codeScanning.Line)

	secretScanning := alerts[2]
	assert.Equal(t, github.SecurityAlertTypeSecretScanning, secretScanning.Type)
	assert.Equal(t, int64(7), secretScanning.Number)
	assert.Equal(t, "AWS Access Key", secretScanning.SecretTypeDisplayName)
}

func TestListSecurityAlerts_GHASNotEnabled_OnlyDependabot(t *testing.T) {
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/repos/"+testRepo+"/dependabot/alerts" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`[
					{"number":1,"html_url":"https://gh/security/dependabot/1",
					 "created_at":"2026-08-19T16:34:44Z",
					 "dependency":{"package":{"name":"lodash","ecosystem":"npm"}},
					 "security_advisory":{"summary":"prototype pollution"},
					 "security_vulnerability":{"severity":"high"}}
				]`))
				return
			}
			// code-scanning/secret-scanning 404 when GHAS isn't enabled.
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"no analysis found"}`))
		}))
	defer cleanup()

	alerts, err := newClient().ListSecurityAlerts(context.Background())
	require.NoError(t, err)
	require.Len(t, alerts, 1)
	assert.Equal(t, github.SecurityAlertTypeDependabot, alerts[0].Type)
}

func TestListSecurityAlerts_NotConfigured_NoConnection(t *testing.T) {
	// A distinct token literal avoids an unparam false positive.
	c := github.New(logging.NewNopLogger(), stubToken("unused"), configNotConnected())
	_, err := c.ListSecurityAlerts(context.Background())
	require.ErrorIs(t, err, github.ErrNotConfigured)
}

func TestListSecurityAlerts_CachesResult(t *testing.T) {
	requests := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			requests++
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/repos/"+testRepo+"/dependabot/alerts" {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}))
	defer cleanup()

	c := newClient()
	_, err := c.ListSecurityAlerts(context.Background())
	require.NoError(t, err)
	_, err = c.ListSecurityAlerts(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 3, requests, "second call must be served from cache")
}

func TestListSecurityAlerts_ServerError_Retries(t *testing.T) {
	attempts := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			attempts++
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
	defer cleanup()

	_, err := newClient().ListSecurityAlerts(context.Background())
	require.Error(t, err)
	assert.Equal(t, 4, attempts, "5xx must retry up to maxAttempts")
}

func TestListWorkflowRuns_ComputesDurationForCompletedRuns(t *testing.T) {
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Query().Get("event") {
			case "pull_request":
				_, _ = w.Write([]byte(`{"workflow_runs":[
					{"id":1,"name":"CI","event":"pull_request","head_branch":"feat",
					 "status":"completed","conclusion":"success",
					 "html_url":"https://gh/run/1",
					 "run_started_at":"2026-07-01T10:00:00Z",
					 "updated_at":"2026-07-01T10:05:00Z"}
				]}`))
			case "push":
				_, _ = w.Write([]byte(`{"workflow_runs":[
					{"id":2,"name":"CI","event":"push","head_branch":"main",
					 "status":"in_progress","conclusion":"",
					 "html_url":"https://gh/run/2",
					 "run_started_at":"2026-07-01T11:00:00Z",
					 "updated_at":"2026-07-01T11:00:00Z"}
				]}`))
			}
		}))
	defer cleanup()

	runs, err := newClient().ListWorkflowRuns(context.Background())
	require.NoError(t, err)
	require.Len(t, runs, 2)

	assert.Equal(t, "push", runs[0].Event)
	assert.Equal(t, "in_progress", runs[0].Status)
	assert.Equal(t, int64(0), runs[0].DurationMs)

	assert.Equal(t, "pull_request", runs[1].Event)
	assert.Equal(t, int64(5*60*1000), runs[1].DurationMs)
}

func TestListWorkflowRuns_SortsNewestFirstAcrossEvents(t *testing.T) {
	run := func(id int, event, started string) string {
		return fmt.Sprintf(`{"id":%d,"name":"CI","event":%q,"status":"completed",
			"conclusion":"success","run_started_at":%q,"updated_at":%q}`,
			id, event, started, started)
	}
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Query().Get("event") {
			case "pull_request":
				_, _ = w.Write([]byte(`{"workflow_runs":[` +
					run(1, "pull_request", "2026-09-20T10:00:00Z") + `,` +
					run(4, "pull_request", "2026-10-06T10:00:00Z") + `]}`))
			case "push":
				_, _ = w.Write([]byte(`{"workflow_runs":[` +
					run(3, "push", "2026-10-06T11:00:00Z") + `,` +
					run(2, "push", "2026-10-01T10:00:00Z") + `]}`))
			}
		}))
	defer cleanup()

	runs, err := newClient().ListWorkflowRuns(context.Background())
	require.NoError(t, err)

	ids := make([]int64, 0, len(runs))
	for _, r := range runs {
		ids = append(ids, r.ID)
	}
	assert.Equal(t, []int64{3, 4, 2, 1}, ids)
}

func TestListWorkflowRuns_NotConfigured_NoConnection(t *testing.T) {
	c := github.New(logging.NewNopLogger(), stubToken("unused"), configNotConnected())
	_, err := c.ListWorkflowRuns(context.Background())
	require.ErrorIs(t, err, github.ErrNotConfigured)
}

func TestListWorkflowRuns_CachesResult(t *testing.T) {
	requests := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			requests++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"workflow_runs":[]}`))
		}))
	defer cleanup()

	c := newClient()
	_, err := c.ListWorkflowRuns(context.Background())
	require.NoError(t, err)
	_, err = c.ListWorkflowRuns(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 2, requests, "second call must be served from cache")
}

func TestListWorkflowRunJobs_ComputesDurationForCompletedJobs(t *testing.T) {
	cleanup := buildServer(jsonHandler(http.StatusOK, `{"jobs":[
		{"name":"test","status":"completed","conclusion":"success",
		 "started_at":"2026-07-01T10:00:00Z","completed_at":"2026-07-01T10:05:00Z"},
		{"name":"lint","status":"in_progress","conclusion":"",
		 "started_at":"2026-07-01T10:00:00Z","completed_at":"0001-01-01T00:00:00Z"}
	]}`))
	defer cleanup()

	jobs, err := newClient().ListWorkflowRunJobs(context.Background(), 1)
	require.NoError(t, err)
	require.Len(t, jobs, 2)

	assert.Equal(t, "test", jobs[0].Name)
	assert.Equal(t, int64(5*60*1000), jobs[0].DurationMs)

	assert.Equal(t, "lint", jobs[1].Name)
	assert.Equal(t, int64(0), jobs[1].DurationMs)
}

func TestListWorkflowRunJobs_NotConfigured_NoConnection(t *testing.T) {
	c := github.New(logging.NewNopLogger(), stubToken("unused"), configNotConnected())
	_, err := c.ListWorkflowRunJobs(context.Background(), 1)
	require.ErrorIs(t, err, github.ErrNotConfigured)
}

func TestListWorkflowRunJobs_ServerError_Retries(t *testing.T) {
	attempts := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			attempts++
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
	defer cleanup()

	_, err := newClient().ListWorkflowRunJobs(context.Background(), 1)
	require.Error(t, err)
	assert.Equal(t, 4, attempts, "5xx must retry up to maxAttempts")
}

func jsonHandler(status int, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
}

func TestGetJobLogs_ReturnsPlainText(t *testing.T) {
	var path string
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			path = r.URL.Path
			_, _ = w.Write([]byte("line1\nFAIL\n"))
		}))
	defer cleanup()

	text, err := newClient().GetJobLogs(context.Background(), 77)
	require.NoError(t, err)
	assert.Equal(t, "line1\nFAIL\n", text)
	assert.Contains(t, path, "/actions/jobs/77/logs")
}

func TestGetJobLogs_AccessDenied(t *testing.T) {
	cleanup := buildServer(jsonHandler(http.StatusForbidden, `{"message":"no"}`))
	defer cleanup()

	_, err := newClient().GetJobLogs(context.Background(), 1)
	require.ErrorIs(t, err, github.ErrAccessDenied)
}

func TestGetJobLogs_NotConfigured_NoConnection(t *testing.T) {
	c := github.New(logging.NewNopLogger(), stubToken("unused"), configNotConnected())
	_, err := c.GetJobLogs(context.Background(), 1)
	require.ErrorIs(t, err, github.ErrNotConfigured)
}

func TestListWorkflowRuns_ReportsPullRequestNumber(t *testing.T) {
	cleanup := buildServer(jsonHandler(http.StatusOK, `{"workflow_runs":[
		{"id":1,"event":"pull_request","status":"completed","conclusion":"failure",
		 "pull_requests":[{"number":42}],"run_started_at":"2026-07-01T10:00:00Z"}
	]}`))
	defer cleanup()

	runs, err := newClient().ListWorkflowRuns(context.Background())
	require.NoError(t, err)
	require.NotEmpty(t, runs)
	assert.Equal(t, int64(42), runs[0].PRNumber)
}
