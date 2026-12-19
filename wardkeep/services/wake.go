package services

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

// wakeup tells held ClaimJob calls that something claimable may have changed.
// A nil wakeup never wakes.
type wakeup struct {
	mu sync.Mutex
	ch chan struct{}
}

// channel returns the channel the next notify closes. Take it before looking
// for work, so a notify between the look and the wait is not lost.
func (w *wakeup) channel() <-chan struct{} {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ch == nil {
		w.ch = make(chan struct{})
	}
	return w.ch
}

func (w *wakeup) notify() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ch != nil {
		close(w.ch)
		w.ch = nil
	}
}

// wakingJobs notifies after the job writes that queue work or free capacity.
type wakingJobs struct {
	JobStore

	w *wakeup
}

func (s wakingJobs) Create(ctx context.Context, j models.Job) (*models.Job, error) {
	job, err := s.JobStore.Create(ctx, j)
	if err == nil {
		s.w.notify()
	}
	return job, err
}

func (s wakingJobs) Complete(
	ctx context.Context,
	id uuid.UUID,
	status models.JobStatus,
	outcome, sessionID, prURL string,
	runnerID uuid.UUID,
	limited bool,
	limitResetsAt *time.Time,
) (*models.Job, error) {
	job, err := s.JobStore.Complete(
		ctx, id, status, outcome, sessionID, prURL, runnerID, limited, limitResetsAt)
	if err == nil {
		s.w.notify()
	}
	return job, err
}

func (s wakingJobs) CancelForTask(
	ctx context.Context,
	taskID uuid.UUID,
) (*models.Job, error) {
	job, err := s.JobStore.CancelForTask(ctx, taskID)
	if err == nil {
		s.w.notify()
	}
	return job, err
}

func (s wakingJobs) CancelRoutine(
	ctx context.Context,
	repoID uuid.UUID,
	routine string,
) (*models.Job, error) {
	job, err := s.JobStore.CancelRoutine(ctx, repoID, routine)
	if err == nil {
		s.w.notify()
	}
	return job, err
}

func (s wakingJobs) ExpireLost(
	ctx context.Context,
	cutoff time.Time,
) ([]models.Job, error) {
	jobs, err := s.JobStore.ExpireLost(ctx, cutoff)
	if err == nil && len(jobs) > 0 {
		s.w.notify()
	}
	return jobs, err
}

func (s wakingJobs) ExpirePinned(
	ctx context.Context,
	cutoff time.Time,
) ([]models.Job, error) {
	jobs, err := s.JobStore.ExpirePinned(ctx, cutoff)
	if err == nil && len(jobs) > 0 {
		s.w.notify()
	}
	return jobs, err
}

// wakingChats notifies after the chat writes a runner may claim.
type wakingChats struct {
	ChatStore

	w *wakeup
}

func (s wakingChats) Start(
	ctx context.Context,
	c models.ChatSession,
	createdBy string,
) (*models.ChatSession, error) {
	session, err := s.ChatStore.Start(ctx, c, createdBy)
	if err == nil {
		s.w.notify()
	}
	return session, err
}

func (s wakingChats) Reopen(
	ctx context.Context,
	id uuid.UUID,
	createdBy string,
) (*models.ChatSession, error) {
	session, err := s.ChatStore.Reopen(ctx, id, createdBy)
	if err == nil {
		s.w.notify()
	}
	return session, err
}

func (s wakingChats) Limit(
	ctx context.Context,
	id uuid.UUID,
	resets *time.Time,
) (*models.ChatSession, error) {
	session, err := s.ChatStore.Limit(ctx, id, resets)
	if err == nil {
		s.w.notify()
	}
	return session, err
}

func (s wakingChats) Pause(
	ctx context.Context,
	id uuid.UUID,
) (*models.ChatSession, error) {
	session, err := s.ChatStore.Pause(ctx, id)
	if err == nil {
		s.w.notify()
	}
	return session, err
}

func (s wakingChats) Stop(
	ctx context.Context,
	id uuid.UUID,
	report string,
	jobStatus models.JobStatus,
) (*models.ChatSession, error) {
	session, err := s.ChatStore.Stop(ctx, id, report, jobStatus)
	if err == nil {
		s.w.notify()
	}
	return session, err
}
