//nolint:exhaustruct // stubs and zero values: only the requeue path matters
package services

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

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

// commentedTask serves a task's comments.
type commentedTask struct {
	TaskStore

	comments []models.Comment
}

func (c *commentedTask) Comments(context.Context, uuid.UUID) ([]models.Comment, error) {
	return c.comments, nil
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
	s := &JobService{jobs: newJobRoles(store), tasks: newTaskRoles(&commentedTask{})}

	body, next, err := s.stopped(context.Background(), &models.Job{}, true, "")
	require.NoError(t, err)
	assert.Equal(t, models.StatusInProgress, next)
	assert.Equal(t, 1, store.created)
	assert.Contains(t, body, "queued again")
}

func TestARunnerFaultStopsRequeuingTheTaskAtTheCap(t *testing.T) {
	store := &historyJobs{history: envFaulted(maxEnvRequeues)}
	s := &JobService{jobs: newJobRoles(store), tasks: newTaskRoles(&commentedTask{})}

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
	s := &JobService{jobs: newJobRoles(store), tasks: newTaskRoles(&commentedTask{})}

	_, next, err := s.stopped(context.Background(), &models.Job{}, true, "")
	require.NoError(t, err)
	assert.Equal(t, models.StatusInProgress, next)
}

func TestAHumanMoveToReadyRestartsTheRunnerFaultCount(t *testing.T) {
	at := time.Now()
	history := envFaulted(maxEnvRequeues)
	for i := range history {
		history[i].CreatedAt = at.Add(-time.Hour)
	}
	store := &historyJobs{history: history}
	tasks := &commentedTask{comments: []models.Comment{
		{Author: models.EnvFaultResetAuthor, CreatedAt: at},
	}}
	s := &JobService{jobs: newJobRoles(store), tasks: newTaskRoles(tasks)}

	_, next, err := s.stopped(context.Background(), &models.Job{}, true, "")
	require.NoError(t, err)
	assert.Equal(t, models.StatusInProgress, next)
	assert.Equal(t, 1, store.created)
}

// movingTasks serves one task and records the comments added to it.
type movingTasks struct {
	TaskStore

	from     models.Status
	comments []string
}

func (m *movingTasks) Get(context.Context, uuid.UUID) (*models.Task, error) {
	return &models.Task{Status: m.from, Title: "t", Body: "b"}, nil
}

func (m *movingTasks) Move(
	_ context.Context,
	_ uuid.UUID,
	status models.Status,
) (*models.Task, error) {
	return &models.Task{Status: status}, nil
}

func (m *movingTasks) AddComment(
	_ context.Context,
	_ uuid.UUID,
	author, _ string,
) (*models.Comment, error) {
	m.comments = append(m.comments, author)
	return &models.Comment{}, nil
}

func TestOnlyAHumanMoveOutOfNeedsYouResetsTheFaultCount(t *testing.T) {
	human := models.Actor{Kind: models.ActorHuman, ID: "u", Browser: true, Admin: true}
	for name, tc := range map[string]struct {
		from  models.Status
		actor models.Actor
		reset bool
	}{
		"human from needs you": {models.StatusNeedsYou, human, true},
		"human from backlog":   {models.StatusBacklog, human, false},
		"agent from needs you": {
			models.StatusNeedsYou, models.Actor{Kind: models.ActorAgent, ID: "a"}, false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			tasks := &movingTasks{from: tc.from}
			s := &TaskService{read: tasks, edit: tasks, stages: tasks}
			_, err := s.Move(t.Context(), tc.actor, uuid.New(), models.StatusReady)
			require.NoError(t, err)
			reset := slices.Contains(tasks.comments, models.EnvFaultResetAuthor)
			assert.Equal(t, tc.reset, reset)
		})
	}
}
