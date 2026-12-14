//nolint:exhaustruct // stubs and zero values: only the requeue path matters
package services

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/models"
)

// historyJobs serves a task's jobs, newest first, and counts requeues.
type historyJobs struct {
	JobStore

	history []models.Job
	created int
}

func (h *historyJobs) ByTask(context.Context, uuid.UUID) ([]models.Job, error) {
	return h.history, nil
}

func (h *historyJobs) Create(context.Context, models.Job) (*models.Job, error) {
	h.created++
	return &models.Job{}, nil
}

func envFaulted(n int) []models.Job {
	jobs := make([]models.Job, n)
	for i := range jobs {
		jobs[i].Outcome = envFaultPrefix + "the Nix store refused a write; requeued."
	}
	return jobs
}

func TestARunnerFaultRequeuesTheTaskUntilTheCap(t *testing.T) {
	store := &historyJobs{history: envFaulted(maxEnvRequeues - 1)}
	s := &JobService{jobs: store}

	body, next, err := s.stopped(context.Background(), &models.Job{}, true, "")
	require.NoError(t, err)
	assert.Equal(t, models.StatusInProgress, next)
	assert.Equal(t, 1, store.created)
	assert.Contains(t, body, "queued again")
}

func TestARunnerFaultStopsRequeuingTheTaskAtTheCap(t *testing.T) {
	store := &historyJobs{history: envFaulted(maxEnvRequeues)}
	s := &JobService{jobs: store}

	body, next, err := s.stopped(context.Background(), &models.Job{}, true, "")
	require.NoError(t, err)
	assert.Equal(t, models.StatusNeedsYou, next)
	assert.Zero(t, store.created)
	assert.True(t, strings.Contains(body, "fix the runner"), body)
}

func TestAnotherFailureEndsTheRunnerFaultStreak(t *testing.T) {
	history := append(envFaulted(2), models.Job{Outcome: "Did it."})
	history = append(history, envFaulted(maxEnvRequeues)...)
	store := &historyJobs{history: history}
	s := &JobService{jobs: store}

	_, next, err := s.stopped(context.Background(), &models.Job{}, true, "")
	require.NoError(t, err)
	assert.Equal(t, models.StatusInProgress, next)
}
