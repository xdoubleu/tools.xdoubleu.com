package services_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	svc := services.New(services.Stores{
		Tasks: store.Tasks, Repos: store.Repos, Runners: store.Runners,
		Jobs: store.Jobs, Events: store.Events, Settings: store.Settings,
		Linked: store.Linked, Lingering: store.Lingering, Routines: store.Routines,
		Chats: store.Chats, CI: store.CI,
	}, nil, nil, nil, "", "")
	actor := models.Actor{
		Kind: models.ActorHuman, ID: "u", Browser: true, Admin: true, Via: "",
	}
	repo, err := svc.Repos.Create(t.Context(), actor, services.RepoInput{
		Owner: "acme", Name: "widgets", DefaultBranch: "main", TimeLimitMinutes: 30,
		AutoPickup: false, RequireReview: false, SentryProject: "",
		RedPRLabel: "", RedPRBranchPrefix: "",
	})
	require.NoError(t, err)
	return &monitorEnv{store: store, svc: svc, repoID: repo.ID, actor: actor}
}

func (e *monitorEnv) runner(t *testing.T) uuid.UUID {
	t.Helper()
	list, err := e.store.Runners.List(t.Context())
	require.NoError(t, err)
	if len(list) > 0 {
		return list[0].ID
	}
	rn, err := e.store.Runners.Create(t.Context(), "r", "t", uuid.NewString(),
		time.Now().Add(time.Hour))
	require.NoError(t, err)
	return rn.ID
}

// finish runs the routine once and ends its job with status.
func (e *monitorEnv) finish(t *testing.T, name string, status models.JobStatus) {
	t.Helper()
	_, err := e.svc.Jobs.SaveRoutine(t.Context(), e.actor, services.RoutineInput{
		Name: name, RepoID: e.repoID, Enabled: false, IntervalMinutes: 0,
	})
	require.NoError(t, err)
	_, err = e.svc.Jobs.RunRoutine(t.Context(), e.actor, name)
	require.NoError(t, err)
	runner := e.runner(t)
	job, err := e.store.Jobs.Claim(t.Context(), runner, 1, "", "", false)
	require.NoError(t, err)
	_, err = e.store.Jobs.Complete(t.Context(), job.ID, status, "boom", "", "",
		runner, false, nil)
	require.NoError(t, err)
}

type fakeSource struct {
	issues []services.Issue
	err    error
}

func (fakeSource) Name() string { return "Fake" }

func (f fakeSource) Issues(context.Context) ([]services.Issue, error) {
	return f.issues, f.err
}

func TestAFailedRoutineRunIsAnOpenIssueUntilItSucceeds(t *testing.T) {
	e := newMonitorEnv(t)
	health := services.FactoryHealth{Jobs: e.svc.Jobs, Now: nil}
	e.finish(t, "sweep", models.JobFailed)

	issues, err := health.Issues(t.Context())
	require.NoError(t, err)
	require.Len(t, issues, 1)
	assert.Contains(t, issues[0].Title, "Routine sweep")
	assert.Equal(t, services.SeverityCritical, issues[0].Severity)

	e.finish(t, "sweep", models.JobSucceeded)
	issues, err = health.Issues(t.Context())
	require.NoError(t, err)
	assert.Empty(t, issues)
}

func TestFailedTaskJobsAreOpenIssuesForAWeek(t *testing.T) {
	e := newMonitorEnv(t)
	task, err := e.svc.Tasks.Create(t.Context(), e.actor, e.repoID, services.TaskInput{
		Title: "t", Body: "b", Priority: "", Labels: nil, Status: "",
	})
	require.NoError(t, err)
	var queued models.Job
	queued.TaskID, queued.RepoID, queued.Kind = task.ID, e.repoID, models.JobKindTask
	queued.Prompt = "p"
	_, err = e.store.Jobs.Create(t.Context(), queued)
	require.NoError(t, err)
	runner := e.runner(t)
	job, err := e.store.Jobs.Claim(t.Context(), runner, 1, "", "", false)
	require.NoError(t, err)
	_, err = e.store.Jobs.Complete(t.Context(), job.ID, models.JobFailed, "x", "", "",
		runner, false, nil)
	require.NoError(t, err)

	now := time.Now()
	issues, err := services.FactoryHealth{
		Jobs: e.svc.Jobs, Now: func() time.Time { return now },
	}.Issues(t.Context())
	require.NoError(t, err)
	require.Len(t, issues, 1)
	assert.Contains(t, issues[0].Title, "failed")
	assert.Equal(t, "/factory", issues[0].Link)

	issues, err = services.FactoryHealth{
		Jobs: e.svc.Jobs, Now: func() time.Time { return now.Add(8 * 24 * time.Hour) },
	}.Issues(t.Context())
	require.NoError(t, err)
	assert.Empty(t, issues)
}

func TestAFailedSourceShowsItsErrorAndCountsNothing(t *testing.T) {
	good := fakeSource{err: nil, issues: []services.Issue{{
		Title: "x", Severity: services.SeverityWarning, Link: "/", Since: time.Now(),
	}}}
	bad := fakeSource{
		err: errors.New("down"),
		issues: []services.Issue{{
			Title: "partial", Severity: "", Link: "", Since: time.Time{},
		}},
	}

	rep := (&services.Monitor{Sources: []services.MonitorSource{good, bad}}).Report(
		t.Context())

	assert.Equal(t, 1, rep.Count)
	require.Len(t, rep.Sections, 2)
	assert.Len(t, rep.Sections[0].Issues, 1)
	assert.Equal(t, "down", rep.Sections[1].Error)
	assert.Empty(t, rep.Sections[1].Issues)
}
