//nolint:exhaustruct // fixtures set what a case needs
package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/models"
)

type healthJobs struct {
	JobStore
	last   *models.Job
	failed []models.Job
}

func (h healthJobs) LastForRoutine(
	context.Context, uuid.UUID, string,
) (*models.Job, error) {
	return h.last, nil
}

func (h healthJobs) FailedSince(
	_ context.Context,
	since time.Time,
	_ int,
) ([]models.Job, error) {
	var out []models.Job
	for _, j := range h.failed {
		if j.FinishedAt.After(since) {
			out = append(out, j)
		}
	}
	return out, nil
}

type healthRoutines struct{ RoutineStore }

func (healthRoutines) List(context.Context) ([]models.Routine, error) {
	return []models.Routine{{Name: "sweep"}}, nil
}

func TestAFailedRoutineRunIsAnOpenIssueUntilItSucceeds(t *testing.T) {
	jobs := healthJobs{last: &models.Job{Status: models.JobFailed}}
	health := FactoryHealth{
		Jobs: &JobService{jobs: newJobRoles(jobs), routines: healthRoutines{}},
	}

	issues, err := health.Issues(t.Context())
	require.NoError(t, err)
	require.Len(t, issues, 1)
	assert.Contains(t, issues[0].Title, "Routine sweep")
	assert.Equal(t, SeverityCritical, issues[0].Severity)

	jobs.last = &models.Job{Status: models.JobSucceeded}
	health.Jobs = &JobService{jobs: newJobRoles(jobs), routines: healthRoutines{}}
	issues, err = health.Issues(t.Context())
	require.NoError(t, err)
	assert.Empty(t, issues)
}

func TestFailedTaskJobsAreOpenIssuesForAWeek(t *testing.T) {
	now := time.Now()
	finished := now.Add(-time.Hour)
	jobs := healthJobs{failed: []models.Job{{
		Status: models.JobFailed, TaskNumber: 7, FinishedAt: &finished,
	}}}
	svc := &JobService{jobs: newJobRoles(jobs), routines: emptyRoutines{}}

	issues, err := FactoryHealth{
		Jobs: svc, Now: func() time.Time { return now },
	}.Issues(t.Context())
	require.NoError(t, err)
	require.Len(t, issues, 1)
	assert.Contains(t, issues[0].Title, "T-7")
	assert.Equal(t, "/factory", issues[0].Link)

	issues, err = FactoryHealth{
		Jobs: svc, Now: func() time.Time { return now.Add(8 * 24 * time.Hour) },
	}.Issues(t.Context())
	require.NoError(t, err)
	assert.Empty(t, issues)
}

type emptyRoutines struct{ RoutineStore }

func (emptyRoutines) List(context.Context) ([]models.Routine, error) { return nil, nil }

type fakeSource struct {
	issues []Issue
	err    error
}

func (fakeSource) Name() string { return "Fake" }

func (f fakeSource) Issues(context.Context) ([]Issue, error) { return f.issues, f.err }

func TestAFailedSourceShowsItsErrorAndCountsNothing(t *testing.T) {
	good := fakeSource{issues: []Issue{{
		Title: "x", Severity: SeverityWarning, Link: "/", Since: time.Now(),
	}}}
	bad := fakeSource{err: errors.New("down"), issues: []Issue{{Title: "partial"}}}

	rep := (&Monitor{Sources: []MonitorSource{good, bad}}).Report(t.Context())

	assert.Equal(t, 1, rep.Count)
	require.Len(t, rep.Sections, 2)
	assert.Len(t, rep.Sections[0].Issues, 1)
	assert.Equal(t, "down", rep.Sections[1].Error)
	assert.Empty(t, rep.Sections[1].Issues)
}
