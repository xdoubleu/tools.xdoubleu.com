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

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

// historyJobs serves a task's jobs, newest first, and counts requeues.
type historyJobs struct {
	JobStore

	history []domain.Job
	created int
}

func (h *historyJobs) ByTask(context.Context, uuid.UUID) ([]domain.Job, error) {
	return h.history, nil
}

func (h *historyJobs) Create(context.Context, domain.Job) (*domain.Job, error) {
	h.created++
	return &domain.Job{}, nil
}

// commentedTask serves a task's comments.
type commentedTask struct {
	TaskStore

	comments []domain.Comment
}

func (c *commentedTask) Comments(context.Context, uuid.UUID) ([]domain.Comment, error) {
	return c.comments, nil
}

func envFaulted(n int) []domain.Job {
	jobs := make([]domain.Job, n)
	for i := range jobs {
		jobs[i].Outcome = envFaultPrefix + "the Nix store refused a write; requeued."
	}
	return jobs
}

func TestARunnerFaultRequeuesTheTaskUntilTheCap(t *testing.T) {
	store := &historyJobs{history: envFaulted(maxEnvRequeues - 1)}
	s := &JobService{jobs: store, tasks: &commentedTask{}}

	body, next, err := s.stopped(context.Background(), &domain.Job{}, true, "")
	require.NoError(t, err)
	assert.Equal(t, domain.StatusInProgress, next)
	assert.Equal(t, 1, store.created)
	assert.Contains(t, body, "queued again")
}

func TestARunnerFaultStopsRequeuingTheTaskAtTheCap(t *testing.T) {
	store := &historyJobs{history: envFaulted(maxEnvRequeues)}
	s := &JobService{jobs: store, tasks: &commentedTask{}}

	body, next, err := s.stopped(context.Background(), &domain.Job{}, true, "")
	require.NoError(t, err)
	assert.Equal(t, domain.StatusNeedsYou, next)
	assert.Zero(t, store.created)
	assert.True(t, strings.Contains(body, "fix the runner"), body)
}

func TestAnotherFailureEndsTheRunnerFaultStreak(t *testing.T) {
	history := append(envFaulted(2), domain.Job{Outcome: "Did it."})
	history = append(history, envFaulted(maxEnvRequeues)...)
	store := &historyJobs{history: history}
	s := &JobService{jobs: store, tasks: &commentedTask{}}

	_, next, err := s.stopped(context.Background(), &domain.Job{}, true, "")
	require.NoError(t, err)
	assert.Equal(t, domain.StatusInProgress, next)
}

func TestAHumanMoveToReadyRestartsTheRunnerFaultCount(t *testing.T) {
	at := time.Now()
	history := envFaulted(maxEnvRequeues)
	for i := range history {
		history[i].CreatedAt = at.Add(-time.Hour)
	}
	store := &historyJobs{history: history}
	tasks := &commentedTask{comments: []domain.Comment{
		{Author: domain.EnvFaultResetAuthor, CreatedAt: at},
	}}
	s := &JobService{jobs: store, tasks: tasks}

	_, next, err := s.stopped(context.Background(), &domain.Job{}, true, "")
	require.NoError(t, err)
	assert.Equal(t, domain.StatusInProgress, next)
	assert.Equal(t, 1, store.created)
}

// movingTasks serves one task and records the comments added to it.
type movingTasks struct {
	TaskStore

	from     domain.Status
	comments []string
}

func (m *movingTasks) Get(context.Context, uuid.UUID) (*domain.Task, error) {
	return &domain.Task{Status: m.from, Title: "t", Body: "b"}, nil
}

func (m *movingTasks) Move(
	_ context.Context,
	_ uuid.UUID,
	status domain.Status,
) (*domain.Task, error) {
	return &domain.Task{Status: status}, nil
}

func (m *movingTasks) AddComment(
	_ context.Context,
	_ uuid.UUID,
	author, _ string,
) (*domain.Comment, error) {
	m.comments = append(m.comments, author)
	return &domain.Comment{}, nil
}

func TestOnlyAHumanMoveOutOfNeedsYouResetsTheFaultCount(t *testing.T) {
	human := domain.Actor{Kind: domain.ActorHuman, ID: "u", Browser: true, Admin: true}
	for name, tc := range map[string]struct {
		from  domain.Status
		actor domain.Actor
		reset bool
	}{
		"human from needs you": {domain.StatusNeedsYou, human, true},
		"human from backlog":   {domain.StatusBacklog, human, false},
		"agent from needs you": {
			domain.StatusNeedsYou, domain.Actor{Kind: domain.ActorAgent, ID: "a"}, false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			tasks := &movingTasks{from: tc.from}
			s := &TaskService{repo: tasks}
			_, err := s.Move(t.Context(), tc.actor, uuid.New(), domain.StatusReady)
			require.NoError(t, err)
			reset := slices.Contains(tasks.comments, domain.EnvFaultResetAuthor)
			assert.Equal(t, tc.reset, reset)
		})
	}
}
