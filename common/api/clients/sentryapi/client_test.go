package sentryapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"tools.xdoubleu.com/common/api/clients/sentryapi"
	"tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/httpclient"
	"tools.xdoubleu.com/common/api/kit/logging"
	"tools.xdoubleu.com/common/api/oauthconn"
)

const realBaseURL = "https://sentry.io"

//nolint:unparam // always "token" in practice; kept as a param for clarity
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

func configWith(org string, projects ...string) stubConfigStore {
	raw, _ := json.Marshal(struct {
		Org      string   `json:"org"`
		Projects []string `json:"projects"`
	}{Org: org, Projects: projects})
	return stubConfigStore{
		conn: &domain.OAuthConnection{Config: raw}, //nolint:exhaustruct // test fixture
		err:  nil,
	}
}

func configNotConnected() stubConfigStore {
	//nolint:exhaustruct // conn intentionally nil: simulates "not connected"
	return stubConfigStore{err: database.ErrResourceNotFound}
}

func configWithMalformedJSON() stubConfigStore {
	return stubConfigStore{
		conn: &domain.OAuthConnection{ //nolint:exhaustruct // test fixture
			Config: json.RawMessage(`not json`),
		},
		err: nil,
	}
}

func configGetError() stubConfigStore {
	//nolint:exhaustruct // conn intentionally nil: a generic DB error
	return stubConfigStore{err: assert.AnError}
}

func TestMain(m *testing.M) {
	httpclient.SetBackoffBase(time.Millisecond)
	os.Exit(m.Run())
}

func buildServer(handler http.Handler) func() {
	srv := httptest.NewServer(handler)
	sentryapi.SetBaseURL(srv.URL)
	return func() {
		srv.Close()
		sentryapi.SetBaseURL(realBaseURL)
	}
}

func newClient() sentryapi.Client {
	return sentryapi.New(
		logging.NewNopLogger(), stubToken("token"), configWith("org", "proj"),
	)
}

func TestListUnresolvedIssues_ParsesPayload(t *testing.T) {
	body := `[
		{"id":"42","title":"boom","culprit":"main.go","permalink":"https://s/42",
		 "count":"17","lastSeen":"2026-07-10T09:00:00Z","level":"error"}
	]`

	var gotPath, gotQuery, authHeader string
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			gotQuery = r.URL.Query().Get("query")
			authHeader = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}))
	defer cleanup()

	issues, err := newClient().ListUnresolvedIssues(context.Background())
	require.NoError(t, err)
	require.Len(t, issues, 1)
	assert.Equal(t, "42", issues[0].ID)
	assert.Equal(t, "boom", issues[0].Title)
	assert.Equal(t, int64(17), issues[0].Count)
	assert.Equal(t, "error", issues[0].Level)
	assert.Equal(t, "proj", issues[0].Project)
	assert.True(t, strings.HasSuffix(gotPath, "/api/0/projects/org/proj/issues/"))
	assert.Equal(t, "is:unresolved", gotQuery)
	assert.Equal(t, "Bearer token", authHeader)
}

func TestListUnresolvedIssues_MergesMultipleProjectsSortedByLastSeen(t *testing.T) {
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(r.URL.Path, "/proj-a/") {
				_, _ = w.Write([]byte(
					`[{"id":"a1","title":"old","count":"1","lastSeen":"2026-07-01T00:00:00Z"}]`,
				))
				return
			}
			_, _ = w.Write([]byte(
				`[{"id":"b1","title":"new","count":"1","lastSeen":"2026-07-10T00:00:00Z"}]`,
			))
		}))
	defer cleanup()

	c := sentryapi.New(
		logging.NewNopLogger(),
		stubToken("token"),
		configWith("org", "proj-a", "proj-b"),
	)
	issues, err := c.ListUnresolvedIssues(context.Background())
	require.NoError(t, err)
	require.Len(t, issues, 2)
	assert.Equal(t, "b1", issues[0].ID, "newest issue must sort first")
	assert.Equal(t, "proj-b", issues[0].Project)
	assert.Equal(t, "a1", issues[1].ID)
	assert.Equal(t, "proj-a", issues[1].Project)
}

func TestListUnresolvedIssues_MalformedConfig(t *testing.T) {
	c := sentryapi.New(
		logging.NewNopLogger(),
		stubToken("token"),
		configWithMalformedJSON(),
	)
	_, err := c.ListUnresolvedIssues(context.Background())
	require.Error(t, err)
	require.NotErrorIs(t, err, sentryapi.ErrNotConfigured)
}

func TestListUnresolvedIssues_ConfigLookupError(t *testing.T) {
	c := sentryapi.New(logging.NewNopLogger(), stubToken("token"), configGetError())
	_, err := c.ListUnresolvedIssues(context.Background())
	require.ErrorIs(t, err, assert.AnError)
}

func TestListUnresolvedIssues_NotConfigured(t *testing.T) {
	called := false
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))
	defer cleanup()

	cases := []sentryapi.Client{
		sentryapi.New(
			logging.NewNopLogger(),
			stubToken("token"),
			configWith("", "proj"),
		),
		sentryapi.New(logging.NewNopLogger(), stubToken("token"), configWith("org")),
		sentryapi.New(
			logging.NewNopLogger(),
			stubNotConnected(),
			configWith("org", "proj"),
		),
		sentryapi.New(logging.NewNopLogger(), stubToken("token"), configNotConnected()),
	}
	for _, c := range cases {
		_, err := c.ListUnresolvedIssues(context.Background())
		require.ErrorIs(t, err, sentryapi.ErrNotConfigured)
	}
	assert.False(t, called, "must not hit the API when unconfigured")
}

func TestListUnresolvedIssues_CachesResult(t *testing.T) {
	requests := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			requests++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"id":"1","title":"x","count":"1"}]`))
		}))
	defer cleanup()

	c := newClient()
	_, err := c.ListUnresolvedIssues(context.Background())
	require.NoError(t, err)
	_, err = c.ListUnresolvedIssues(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, requests, "second call must be served from cache")
}

func TestListUnresolvedIssues_ServerError_Retries(t *testing.T) {
	attempts := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			attempts++
			w.WriteHeader(http.StatusInternalServerError)
		}))
	defer cleanup()

	_, err := newClient().ListUnresolvedIssues(context.Background())
	require.Error(t, err)
	assert.Equal(t, 4, attempts)
}

func TestListUnresolvedIssues_NonRetryable4xx(t *testing.T) {
	attempts := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			attempts++
			w.WriteHeader(http.StatusForbidden)
		}))
	defer cleanup()

	_, err := newClient().ListUnresolvedIssues(context.Background())
	require.Error(t, err)
	assert.Equal(t, 1, attempts)
}

func TestListUnresolvedIssues_NetworkError(t *testing.T) {
	sentryapi.SetBaseURL("http://127.0.0.1:1")
	defer sentryapi.SetBaseURL(realBaseURL)

	_, err := newClient().ListUnresolvedIssues(context.Background())
	require.Error(t, err)
}

func TestIsTransientAPIError_ServerError(t *testing.T) {
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
	defer cleanup()

	_, err := newClient().ListUnresolvedIssues(context.Background())
	require.Error(t, err)
	assert.True(t, sentryapi.IsTransientAPIError(err))
}

func TestIsTransientAPIError_RateLimited(t *testing.T) {
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}))
	defer cleanup()

	_, err := newClient().ListUnresolvedIssues(context.Background())
	require.Error(t, err)
	assert.True(t, sentryapi.IsTransientAPIError(err))
}

func TestIsTransientAPIError_NonRetryable4xx(t *testing.T) {
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}))
	defer cleanup()

	_, err := newClient().ListUnresolvedIssues(context.Background())
	require.Error(t, err)
	assert.False(t, sentryapi.IsTransientAPIError(err))
}

func TestIsTransientAPIError_Timeout(t *testing.T) {
	cleanup := buildServer(http.HandlerFunc(
		func(_ http.ResponseWriter, _ *http.Request) {
			time.Sleep(50 * time.Millisecond)
		}))
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Millisecond)
	defer cancel()

	_, err := newClient().ListUnresolvedIssues(ctx)
	require.Error(t, err)
	assert.True(t, sentryapi.IsTransientAPIError(err))
}

func TestListTransactionStats_ParsesPayload(t *testing.T) {
	body := `{"data": [
		{"transaction":"GET /api/books","project":"proj",
		 "p95(span.duration)":123.4,"count()":42},
		{"transaction":"GET /api/other-project","project":"other",
		 "p95(span.duration)":999,"count()":5}
	]}`

	var gotPath, authHeader string
	var gotQuery url.Values
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			gotQuery = r.URL.Query()
			authHeader = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}))
	defer cleanup()

	stats, err := newClient().ListTransactionStats(context.Background())
	require.NoError(t, err)
	require.Len(t, stats, 1, "must filter out rows from unconfigured projects")
	assert.Equal(t, "GET /api/books", stats[0].Transaction)
	assert.Equal(t, "proj", stats[0].Project)
	assert.InEpsilon(t, 123.4, stats[0].P95DurationMs, 0.001)
	assert.Equal(t, int64(42), stats[0].RequestCount)
	assert.True(t, strings.HasSuffix(gotPath, "/api/0/organizations/org/events/"))
	assert.Equal(t, "spans", gotQuery.Get("dataset"))
	assert.Equal(t, "is_transaction:true", gotQuery.Get("query"))
	assert.Equal(t, "24h", gotQuery.Get("statsPeriod"))
	assert.Equal(t, "Bearer token", authHeader)
}

func TestListTransactionStats_NotConfigured(t *testing.T) {
	called := false
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))
	defer cleanup()

	c := sentryapi.New(logging.NewNopLogger(), stubToken("token"), configNotConnected())
	_, err := c.ListTransactionStats(context.Background())
	require.ErrorIs(t, err, sentryapi.ErrNotConfigured)
	assert.False(t, called, "must not hit the API when unconfigured")
}

func TestListTransactionStats_CachesResult(t *testing.T) {
	requests := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			requests++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data": []}`))
		}))
	defer cleanup()

	c := newClient()
	_, err := c.ListTransactionStats(context.Background())
	require.NoError(t, err)
	_, err = c.ListTransactionStats(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, requests, "second call must be served from cache")
}

func TestListTransactionStats_ServerError_Retries(t *testing.T) {
	attempts := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			attempts++
			w.WriteHeader(http.StatusInternalServerError)
		}))
	defer cleanup()

	_, err := newClient().ListTransactionStats(context.Background())
	require.Error(t, err)
	assert.Equal(t, 4, attempts)
}

func TestListTransactionStats_ConfigLookupError(t *testing.T) {
	c := sentryapi.New(logging.NewNopLogger(), stubToken("token"), configGetError())
	_, err := c.ListTransactionStats(context.Background())
	require.ErrorIs(t, err, assert.AnError)
}

func TestListTransactionStats_TokenNotConnected(t *testing.T) {
	c := sentryapi.New(
		logging.NewNopLogger(), stubNotConnected(), configWith("org", "proj"),
	)
	_, err := c.ListTransactionStats(context.Background())
	require.ErrorIs(t, err, sentryapi.ErrNotConfigured)
}

func TestResolveIssue_SendsResolvePUT(t *testing.T) {
	var gotMethod, gotPath, gotBody, authHeader string
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			raw, _ := io.ReadAll(r.Body)
			gotBody = string(raw)
			authHeader = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"42","status":"resolved"}`))
		}))
	defer cleanup()

	status, err := newClient().ResolveIssue(context.Background(), "42")
	require.NoError(t, err)
	assert.Equal(t, "resolved", status)
	assert.Equal(t, http.MethodPut, gotMethod)
	assert.True(t, strings.HasSuffix(gotPath, "/api/0/organizations/org/issues/42/"))
	assert.JSONEq(t, `{"status":"resolved"}`, gotBody)
	assert.Equal(t, "Bearer token", authHeader)
}

func TestResolveIssue_InvalidatesCache(t *testing.T) {
	requests := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPut {
				w.WriteHeader(http.StatusOK)
				return
			}
			requests++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"id":"1","title":"x","count":"1"}]`))
		}))
	defer cleanup()

	c := newClient()
	_, err := c.ListUnresolvedIssues(context.Background())
	require.NoError(t, err)
	_, err = c.ResolveIssue(context.Background(), "1")
	require.NoError(t, err)
	_, err = c.ListUnresolvedIssues(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 2, requests, "resolving must invalidate the cached list")
}

func TestResolveIssue_NotConfigured(t *testing.T) {
	c := sentryapi.New(logging.NewNopLogger(), stubToken("token"), configNotConnected())
	_, err := c.ResolveIssue(context.Background(), "42")
	require.ErrorIs(t, err, sentryapi.ErrNotConfigured)
}

func TestResolveIssue_TokenNotConnected(t *testing.T) {
	// Config resolves, so ErrNotConnected here means a stale scope.
	c := sentryapi.New(
		logging.NewNopLogger(), stubNotConnected(), configWith("org", "proj"),
	)
	_, err := c.ResolveIssue(context.Background(), "42")
	require.ErrorIs(t, err, sentryapi.ErrReauthRequired)
}

func TestResolveIssue_TokenError(t *testing.T) {
	tokenErr := func(context.Context) (string, error) { return "", assert.AnError }
	c := sentryapi.New(logging.NewNopLogger(), tokenErr, configWith("org", "proj"))
	_, err := c.ResolveIssue(context.Background(), "42")
	require.ErrorIs(t, err, assert.AnError)
}

func TestResolveIssue_ServerError(t *testing.T) {
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
	defer cleanup()

	_, err := newClient().ResolveIssue(context.Background(), "42")
	require.Error(t, err)
}

func TestResolveIssue_NonRetryable4xx(t *testing.T) {
	attempts := 0
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			attempts++
			w.WriteHeader(http.StatusForbidden)
		}))
	defer cleanup()

	_, err := newClient().ResolveIssue(context.Background(), "42")
	require.Error(t, err)
	assert.Equal(t, 1, attempts)
}

func TestResolveIssue_NetworkError(t *testing.T) {
	sentryapi.SetBaseURL("http://127.0.0.1:1")
	defer sentryapi.SetBaseURL(realBaseURL)

	_, err := newClient().ResolveIssue(context.Background(), "42")
	require.Error(t, err)
}

// issueID goes into the URL path, so anything but a number is refused before
// any request.
func TestResolveIssue_RejectsNonNumericID(t *testing.T) {
	c := sentryapi.New(logging.NewNopLogger(), stubToken("token"), configNotConnected())
	for _, id := range []string{"../projects", "42?x=1", ""} {
		_, err := c.ResolveIssue(context.Background(), id)
		require.Error(t, err)
		assert.NotErrorIs(t, err, sentryapi.ErrNotConfigured)
	}
}

func TestGetLatestEvent_ParsesDBSpans(t *testing.T) {
	body := `{
		"eventID":"e1","title":"N+1 Query","dateCreated":"2026-10-17T07:00:00Z",
		"entries":[{"type":"spans","data":[
			{"span_id":"a","op":"db.query","description":"SELECT 1",
			 "start_timestamp":10.0,"timestamp":10.25},
			{"span_id":"b","op":"http.client","description":"GET /x",
			 "start_timestamp":10.0,"timestamp":11.0}
		]}],
		"occurrence":{"evidenceData":{"offenderSpanIds":["a"]}}
	}`

	var gotPath string
	cleanup := buildServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}))
	defer cleanup()

	ev, err := newClient().GetLatestEvent(context.Background(), "42")
	require.NoError(t, err)
	assert.True(t,
		strings.HasSuffix(gotPath, "/organizations/org/issues/42/events/latest/"))
	assert.Equal(t, "e1", ev.ID)
	require.Len(t, ev.Spans, 1, "only db spans are kept")
	assert.Equal(t, "SELECT 1", ev.Spans[0].Description)
	assert.InDelta(t, 250, ev.Spans[0].DurationMs, 0.001)
	assert.True(t, ev.Spans[0].Offender)
}

func TestGetLatestEvent_InvalidIssueID(t *testing.T) {
	_, err := newClient().GetLatestEvent(context.Background(), "../x")
	require.Error(t, err)
}

func TestGetLatestEvent_NotConfigured(t *testing.T) {
	c := sentryapi.New(logging.NewNopLogger(), stubToken("token"), configNotConnected())
	_, err := c.GetLatestEvent(context.Background(), "42")
	require.ErrorIs(t, err, sentryapi.ErrNotConfigured)
}
