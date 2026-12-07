package local_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/githubapp"
	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/sqlite"
)

type monitorEnv struct {
	store  *sqlite.Store
	svc    *services.Services
	repoID uuid.UUID
	actor  models.Actor
}

func newMonitorEnv(t *testing.T) *monitorEnv {
	t.Helper()
	store, err := sqlite.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	svc := local.NewServices(store, nil)
	actor := models.Actor{
		Kind: models.ActorHuman, ID: "local", Browser: true, Admin: true, Via: "",
	}
	repo, err := svc.Repos.Create(t.Context(), actor, services.RepoInput{
		Owner: "acme", Name: "widgets", DefaultBranch: "main", TimeLimitMinutes: 30,
		AutoPickup: false, RequireReview: false, SentryProject: "",
		RedPRLabel: "", RedPRBranchPrefix: "",
	})
	require.NoError(t, err)
	return &monitorEnv{store: store, svc: svc, repoID: repo.ID, actor: actor}
}

func (e *monitorEnv) routine(t *testing.T, name string, enabled bool, every int) {
	t.Helper()
	_, err := e.svc.Jobs.SaveRoutine(t.Context(), e.actor, services.RoutineInput{
		Name: name, RepoID: e.repoID, Enabled: enabled, IntervalMinutes: every,
	})
	require.NoError(t, err)
}

func (e *monitorEnv) runner(t *testing.T) uuid.UUID {
	t.Helper()
	list, err := e.store.Runners.List(t.Context())
	require.NoError(t, err)
	if len(list) > 0 {
		return list[0].ID
	}
	rn, err := e.store.Runners.Create(t.Context(), "r", "local", uuid.NewString(),
		time.Now().Add(time.Hour))
	require.NoError(t, err)
	return rn.ID
}

// finish runs the routine once and ends its job with status.
func (e *monitorEnv) finish(t *testing.T, name string, status models.JobStatus) {
	t.Helper()
	_, err := e.svc.Jobs.RunRoutine(t.Context(), e.actor, name)
	require.NoError(t, err)
	runner := e.runner(t)
	job, err := e.store.Jobs.Claim(t.Context(), runner, 1, "", "", false)
	require.NoError(t, err)
	_, err = e.store.Jobs.Complete(t.Context(), job.ID, status, "boom\nmore", "", "",
		runner, false, nil)
	require.NoError(t, err)
}

func (e *monitorEnv) monitor(extra ...local.MonitoringSource) *local.Monitor {
	return e.monitorAt(time.Now, extra...)
}

func (e *monitorEnv) monitorAt(
	now func() time.Time, extra ...local.MonitoringSource,
) *local.Monitor {
	sources := append([]local.MonitoringSource{
		local.FactoryHealth{Svc: e.svc, Log: e.store, Now: now},
	}, extra...)
	return &local.Monitor{
		Sources: sources, Log: e.store, Logger: slog.New(slog.DiscardHandler), Now: now,
	}
}

type fakeSource struct {
	issues []local.Issue
	err    error
}

func (fakeSource) Name() string { return "Fake" }

func (f fakeSource) Issues(context.Context) ([]local.Issue, error) {
	return f.issues, f.err
}

func TestFailedRoutineRunIsAnOpenIssueUntilItSucceeds(t *testing.T) {
	e := newMonitorEnv(t)
	e.routine(t, "sweep", false, 0)
	e.finish(t, "sweep", models.JobFailed)

	rep, err := e.monitor().Report(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, rep.Count)
	require.Len(t, rep.Sections[0].Issues, 1)
	assert.Contains(t, rep.Sections[0].Issues[0].Title, "sweep")
	assert.Equal(t, local.SeverityError, rep.Sections[0].Issues[0].Severity)
	require.Len(t, rep.Actions, 1)
	assert.Equal(t, "boom", rep.Actions[0].Outcome)

	e.finish(t, "sweep", models.JobSucceeded)
	n, err := e.monitor().OpenIssues(t.Context())
	require.NoError(t, err)
	assert.Zero(t, n)
}

func TestMissedScheduleIsAnOpenIssue(t *testing.T) {
	e := newMonitorEnv(t)
	e.routine(t, "daily", true, 60)
	e.routine(t, "manual", true, 0)
	e.routine(t, "off", false, 60)

	n, err := e.monitor().OpenIssues(t.Context())
	require.NoError(t, err)
	assert.Zero(t, n, "not due yet")

	later := func() time.Time { return time.Now().Add(2 * time.Hour) }
	rep, err := e.monitorAt(later).Report(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, rep.Count)
	assert.Contains(t, rep.Sections[0].Issues[0].Title, "daily missed")
	assert.Equal(t, local.SeverityWarning, rep.Sections[0].Issues[0].Severity)

	_, err = e.svc.Jobs.RunRoutine(t.Context(), e.actor, "daily")
	require.NoError(t, err)
	rep, err = e.monitorAt(later).Report(t.Context())
	require.NoError(t, err)
	assert.Zero(t, rep.Count, "a queued job is not missed")
}

func TestFailedSourceShowsItsErrorAndCountsNothing(t *testing.T) {
	e := newMonitorEnv(t)
	good := fakeSource{err: nil, issues: []local.Issue{{
		Source: "Fake", Title: "x", Severity: local.SeverityWarning, Link: "/",
		Since: time.Now().Add(-time.Hour),
	}}}
	bad := fakeSource{issues: nil, err: errors.New("down")}
	rep, err := e.monitor(good, bad).Report(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, rep.Count)
	assert.Equal(t, "down", rep.Sections[2].Error)
	assert.GreaterOrEqual(t, rep.Sections[1].Issues[0].AgeSeconds, int64(3600))
}

func TestMonitoringPageAndData(t *testing.T) {
	e := newMonitorEnv(t)
	e.routine(t, "sweep", false, 0)
	e.finish(t, "sweep", models.JobFailed)
	h := local.WithMonitoring(e.monitor(), slog.New(slog.DiscardHandler),
		http.NotFoundHandler())
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)

	for path, want := range map[string]string{
		"/monitoring":       "Monitoring",
		"/local/monitoring": `"count":1`,
		"/other":            "not found",
	} {
		res, err := http.Get(ts.URL + path)
		require.NoError(t, err)
		body := make([]byte, 1<<16)
		n, _ := res.Body.Read(body)
		_ = res.Body.Close()
		assert.Contains(t, string(body[:n]), want, path)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		ts.URL+"/local/monitoring", nil)
	require.NoError(t, err)
	req.Host = "evil.example"
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	_ = res.Body.Close()
	assert.Equal(t, http.StatusForbidden, res.StatusCode)
}

type fakeFindings struct {
	found []githubapp.Finding
	err   error
	calls int
}

func (f *fakeFindings) Findings(
	_ context.Context,
	_, _, _ string,
) ([]githubapp.Finding, error) {
	f.calls++
	return f.found, f.err
}

func TestTheGitHubSourceListsEachReposFindingsAndCachesForAMinute(t *testing.T) {
	e := newMonitorEnv(t)
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	reader := &fakeFindings{found: []githubapp.Finding{{
		Kind: githubapp.KindPullCI, Title: "PR #1 X: checks failing", URL: "pr1",
		Severity: githubapp.SeverityWarning, Since: now.Add(-time.Hour),
	}}, err: nil, calls: 0}
	src := &local.GitHubSource{
		Repos: e.svc.Repos, Reader: func() local.FindingsReader { return reader },
		Now: func() time.Time { return now },
	}

	issues, err := src.Issues(t.Context())
	require.NoError(t, err)
	_, _ = src.Issues(t.Context())

	assert.Equal(t, "GitHub", src.Name())
	require.Len(t, issues, 1)
	assert.Equal(t, "acme/widgets: PR #1 X: checks failing", issues[0].Title)
	assert.Equal(t, "pr1", issues[0].Link)
	assert.Equal(t, 1, reader.calls)
}

func TestTheGitHubSourceKeepsFindingsBesideAReadError(t *testing.T) {
	e := newMonitorEnv(t)
	reader := &fakeFindings{
		found: []githubapp.Finding{{
			Kind: "", Title: "t", URL: "", Severity: "critical", Since: time.Time{},
		}},
		err: errors.New("alerts denied"), calls: 0,
	}
	src := &local.GitHubSource{
		Repos: e.svc.Repos, Reader: func() local.FindingsReader { return reader },
		Now: nil,
	}

	issues, err := src.Issues(t.Context())

	require.ErrorContains(t, err, "acme/widgets: alerts denied")
	assert.Len(t, issues, 1)
}

func TestTheGitHubSourceSaysWhyWithoutAnApp(t *testing.T) {
	e := newMonitorEnv(t)
	src := &local.GitHubSource{
		Repos: e.svc.Repos, Reader: func() local.FindingsReader { return nil },
		Now: nil,
	}

	_, err := src.Issues(t.Context())

	require.ErrorContains(t, err, "no GitHub App")
}
