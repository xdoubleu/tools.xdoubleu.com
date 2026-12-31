package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/jobqueue"
	"tools.xdoubleu.com/platform/api/observability"
	"tools.xdoubleu.com/platform/api/push"
	"tools.xdoubleu.com/platform/api/repositories"
	"tools.xdoubleu.com/platform/api/testhelper"
)

var testKey = strings.Repeat("k", minKeyLength) //nolint:gochecknoglobals // constant

func send(h http.Handler, method, path string, header ...string) *http.Response {
	r := httptest.NewRequest(method, "https://polls.test"+path, http.NoBody)
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec.Result()
}

func TestItDoesNotStartWithoutAStrongKeyOrDatabase(t *testing.T) {
	read := func(key, dsn string) error {
		_, err := readSettings("polls", func(name string) string {
			return map[string]string{"GATEWAY_KEY": key, "DB_DSN": dsn}[name]
		})
		return err
	}
	require.NoError(t, read(testKey, "dsn"))
	require.ErrorIs(t, read("", "dsn"), errWeakKey)
	require.ErrorIs(t, read("short", "dsn"), errWeakKey)
	require.ErrorIs(t, read(testKey, ""), errNoDatabase)

	readPush := func(public string) (settings, error) {
		return readSettings("polls", func(name string) string {
			return map[string]string{
				"GATEWAY_KEY": testKey, "DB_DSN": "dsn", "ENV": "test",
				"WEB_PUSH_VAPID_PUBLIC_KEY":  public,
				"WEB_PUSH_VAPID_PRIVATE_KEY": "private",
				"WEB_PUSH_SUBJECT":           "mailto:me@example.com",
			}[name]
		})
	}
	set, err := readPush("public")
	require.NoError(t, err)
	assert.True(t, set.push.Enabled())
	_, err = readPush("")
	require.Error(t, err)

	_, err = readSettings("family", func(name string) string {
		return map[string]string{
			"GATEWAY_KEY": testKey, "DB_DSN": "dsn", "KEY_FROM_FOOD": "short",
		}[name]
	})
	require.ErrorIs(t, err, errWeakAskerKey)
}

// pagesServer remembers the last request that came through.
func pagesServer(t *testing.T) (*url.URL, func() *http.Request) {
	t.Helper()
	var last *http.Request
	server := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, r *http.Request) { last = r },
	))
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	return address, func() *http.Request { return last }
}

func TestOnlyTheGatewayGetsThrough(t *testing.T) {
	pages, last := pagesServer(t)
	h := front(testKey, pages, directly(testApp{}, nil), logging.NewNopLogger())

	for _, key := range []string{"", "wrong", testKey + "x"} {
		res := send(h, http.MethodGet, "/", KeyHeader, key)
		assert.Equal(t, http.StatusForbidden, res.StatusCode, key)
	}
	assert.Nil(t, last())

	res := send(h, http.MethodGet, "/", KeyHeader, testKey)
	assert.Equal(t, http.StatusOK, res.StatusCode)
}

func TestWhatThePagesHear(t *testing.T) {
	pages, last := pagesServer(t)
	h := front(testKey, pages, directly(testApp{}, nil), logging.NewNopLogger())

	send(h, http.MethodPost, "/new", KeyHeader, testKey,
		userHeader, "u1", groupsHeader, "polls",
		emailHeader, "u1@example.com", "X-Forwarded-For", "203.0.113.7")
	got := last()
	assert.Equal(t, "/new", got.URL.Path)
	assert.Equal(t, "polls.test", got.Host)
	assert.Equal(t, "u1", got.Header.Get(userHeader))
	assert.Equal(t, "polls", got.Header.Get(groupsHeader))
	assert.Equal(t, "u1@example.com", got.Header.Get(emailHeader))
	assert.Equal(t, []string{"203.0.113.7"}, got.Header["X-Forwarded-For"])
	assert.Empty(t, got.Header.Get(KeyHeader))
}

func TestTheRootIsTheAppsHomeAndHealthNeedsNoKey(t *testing.T) {
	pages, last := pagesServer(t)
	h := front(testKey, pages, directly(testApp{}, nil), logging.NewNopLogger())

	res := send(h, http.MethodGet, "/", KeyHeader, testKey)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Equal(t, "/", last().URL.Path)
	assert.Equal(t, http.StatusOK,
		send(h, http.MethodGet, "/healthz").StatusCode)
	assert.Equal(t, "/healthz", last().URL.Path)

	pages.Host = "127.0.0.1:1"
	assert.Equal(t, http.StatusBadGateway,
		send(h, http.MethodGet, "/healthz").StatusCode)
}

type testApp struct{}

func (testApp) ApplyMigrations(context.Context, *pgxpool.Pool) error { return nil }
func (testApp) Shutdown(context.Context) error                       { return nil }
func (testApp) Routes(_ string, r *gate.Router) {
	r.Users().HandleFunc("GET /mine", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "yours")
	})
}

func TestTheGatewaySaysWhoGetsIn(t *testing.T) {
	h, err := apiHandler("polls", testApp{}, testKey, nil, logging.NewNopLogger())
	require.NoError(t, err)

	for want, header := range map[int][]string{
		http.StatusOK:           {userHeader, "u1", groupsHeader, "books,polls"},
		http.StatusForbidden:    {userHeader, "u1", groupsHeader, "books,polls_admin"},
		http.StatusUnauthorized: {groupsHeader, "polls"},
	} {
		res := send(h, http.MethodGet, "/mine", header...)
		assert.Equal(t, want, res.StatusCode, header)
	}
}

func TestWhoManagesAnAppGetsIn(t *testing.T) {
	h, err := apiHandler("books", testApp{}, testKey, nil, logging.NewNopLogger())
	require.NoError(t, err)

	for group, want := range map[string]int{
		"books":         http.StatusOK,
		"books_admin":   http.StatusOK,
		"factory_admin": http.StatusForbidden,
	} {
		res := send(h, http.MethodGet, "/mine", userHeader, "u1", groupsHeader, group)
		assert.Equal(t, want, res.StatusCode, group)
	}
}

func TestPages(t *testing.T) {
	// A page server that stops by itself takes the container with it.
	require.ErrorIs(t, runPages(t.Context(), []string{"true"}), errPagesStopped)

	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- runPages(ctx, []string{"sleep", "60"}) }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case err := <-stopped:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the page server did not stop")
	}
}

func TestPagesHearTheBundledHelperRelease(t *testing.T) {
	t.Setenv("KOBO_GATEWAY_RELEASE", "abc123")
	out := filepath.Join(t.TempDir(), "release")

	err := runPages(t.Context(), []string{
		"sh", "-c", `printf '%s' "$KOBO_GATEWAY_RELEASE" > "$1"`, "sh", out,
	})
	require.ErrorIs(t, err, errPagesStopped)

	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, "abc123", string(raw))
}

type brokenApp struct{ testApp }

func (brokenApp) ApplyMigrations(context.Context, *pgxpool.Pool) error {
	return errors.ErrUnsupported
}

func TestRunStopsWhenItCannotStart(t *testing.T) {
	started := false
	start := func(context.Context, *slog.Logger, *pgxpool.Pool) App {
		started = true
		return brokenApp{testApp{}}
	}
	t.Setenv("DB_DSN", testhelper.NewTestConfig().DBDsn)
	t.Setenv("SENTRY_DSN", "")
	t.Setenv("ENV", "test")

	t.Setenv("GATEWAY_KEY", "short")
	require.ErrorIs(t, Run("polls", start), errWeakKey)
	assert.False(t, started)

	t.Setenv("GATEWAY_KEY", testKey)
	require.ErrorIs(t, Run("polls", start), errors.ErrUnsupported)
}

func TestRunServesUntilItIsStopped(t *testing.T) {
	set := settings{
		env: "test", release: "", sentryDSN: "", gatewayKey: testKey, askerKeys: nil,
		dsn: testhelper.NewTestConfig().DBDsn,
		push: push.Config{
			PublicKey: "public", PrivateKey: "private", Subject: "mailto:me@example.com",
		},
	}
	start := func(context.Context, *slog.Logger, *pgxpool.Pool) App {
		return metricsApp{askedApp{testApp{}}}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- run(ctx, "polls", set, start, []string{"sleep", "60"}) }()

	answers := func(url string, want int) func() bool {
		return func() bool {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			require.NoError(t, err)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				return false
			}
			defer res.Body.Close()
			return res.StatusCode == want
		}
	}
	const within, every = 10 * time.Second, 50 * time.Millisecond
	// From outside only the gateway gets in; the API is there for the pages.
	require.Eventually(t, answers(
		"http://127.0.0.1"+address+"/", http.StatusForbidden,
	), within, every)
	require.Eventually(t, answers(
		"http://"+apiAddress+"/mine", http.StatusUnauthorized,
	), within, every)
	require.Eventually(t, answers(
		"http://127.0.0.1"+askersAddress+"/data", http.StatusUnauthorized,
	), within, every)
	require.Eventually(t, answers(
		"http://"+apiAddress+"/push/config", http.StatusUnauthorized,
	), within, every)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://"+apiAddress+"/push/config", nil)
	require.NoError(t, err)
	req.Header.Set(userHeader, "u1")
	req.Header.Set(groupsHeader, "polls")
	require.Eventually(t, func() bool {
		res, callErr := http.DefaultClient.Do(req)
		if callErr != nil {
			return false
		}
		defer res.Body.Close()
		return res.StatusCode == http.StatusOK
	}, within, every)
	require.Eventually(t, answers(
		"http://127.0.0.1"+metricsAddress+"/metrics", http.StatusOK,
	), within, every)

	cancel()
	require.NoError(t, <-stopped)
}

// workingApp has one job, which it runs right away.
type metricsApp struct{ askedApp }

func (metricsApp) MetricsHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "metrics")
	})
}

type workingApp struct {
	testApp
	queue *jobqueue.JobQueue
	db    *pgxpool.Pool
}

type nightly struct{}

func (nightly) ID() string                              { return "service-nightly" }
func (nightly) Run(context.Context, *slog.Logger) error { return nil }
func (nightly) RunEvery() time.Duration                 { return 24 * time.Hour }

func (a workingApp) Start() error {
	err := a.queue.AddJob(
		observability.NewTrackedJob(nightly{}, a.db),
		func(string, bool, *time.Time) {},
	)
	a.queue.ForceRun(nightly{}.ID())
	return err
}

func (a workingApp) Shutdown(ctx context.Context) error { return a.queue.Wait(ctx) }

func TestAnAppsJobsRunInItsOwnProgram(t *testing.T) {
	db := testhelper.ConnectTestDB(testhelper.NewTestConfig().DBDsn)
	t.Cleanup(db.Close)
	logger := logging.NewNopLogger()
	app := workingApp{
		testApp: testApp{}, db: db,
		queue: jobqueue.NewJobQueue(t.Context(), logger, 1, 1, db),
	}
	require.NoError(t, startJobs(t.Context(), app, db))
	require.NoError(t, app.Shutdown(t.Context()))
	last, err := repositories.NewJobRunsRepository(db).
		LastSuccessAt(t.Context(), nightly{}.ID())
	require.NoError(t, err)
	assert.NotNil(t, last)

	// The same job twice, as an example of jobs that can't start.
	require.Error(t, startJobs(t.Context(), app, db))
	// Without a database there is nothing to remember the runs in.
	db.Close()
	require.Error(t, startJobs(t.Context(), app, db))
	// An app without jobs needs neither.
	require.NoError(t, startJobs(t.Context(), testApp{}, db))
}

// The gateway lets everything under /vote through without signing in.
func TestNoWayAroundTheGatewayThroughAPublicFolder(t *testing.T) {
	pages, last := pagesServer(t)
	h := front(testKey, pages, directly(testApp{}, nil), logging.NewNopLogger())

	for path, want := range map[string]int{
		"/vote/../new":      http.StatusTemporaryRedirect,
		"/vote/%2e%2e/new":  http.StatusNotFound,
		"/vote/..%2fnew":    http.StatusNotFound,
		"/vote/x/%2E./%2e.": http.StatusNotFound,
	} {
		res := send(h, http.MethodGet, path, KeyHeader, testKey)
		assert.Equal(t, want, res.StatusCode, path)
	}
	assert.Nil(t, last())
}

type deviceApp struct{ testApp }

func (deviceApp) DirectPath() string { return "/device/" }

// A device reaches the app itself, as it came; everything else goes to the pages.
func TestDevicesSkipThePages(t *testing.T) {
	pages, last := pagesServer(t)
	var got *http.Request
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.WriteHeader(http.StatusTeapot)
	})
	h := front(testKey, pages, directly(deviceApp{testApp{}}, api), logging.NewNopLogger())

	res := send(h, "PATCH", "/device/x?y=1", KeyHeader, testKey,
		"X-Forwarded-Proto", "https", "X-Odd", "1")
	assert.Equal(t, http.StatusTeapot, res.StatusCode)
	require.NotNil(t, got)
	assert.Equal(t, "/device/x?y=1", got.URL.RequestURI())
	assert.Equal(t, "https", got.Header.Get("X-Forwarded-Proto"))
	assert.Equal(t, "1", got.Header.Get("X-Odd"))
	assert.Empty(t, got.Header.Get(KeyHeader))
	assert.Nil(t, last())

	got = nil
	for path, want := range map[string]int{
		"/device/x":            http.StatusForbidden,
		"/device/%2e%2e/admin": http.StatusForbidden,
	} {
		assert.Equal(t, want, send(h, http.MethodGet, path).StatusCode, path)
	}
	res = send(h, http.MethodGet, "/device/%2e%2e/admin", KeyHeader, testKey)
	assert.Equal(t, http.StatusNotFound, res.StatusCode)
	send(h, http.MethodGet, "/devices", KeyHeader, testKey)
	assert.Equal(t, "/devices", last().URL.Path)
	assert.Nil(t, got)

	assert.False(t, directly(testApp{}, api).has("/"))
}
