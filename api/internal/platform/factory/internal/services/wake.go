package services

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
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

func (s wakingJobs) Create(ctx context.Context, j domain.Job) (*domain.Job, error) {
	job, err := s.JobStore.Create(ctx, j)
	if err == nil {
		s.w.notify()
	}
	return job, err
}

func (s wakingJobs) Complete(
	ctx context.Context,
	id uuid.UUID,
	status domain.JobStatus,
	outcome, sessionID, prURL string,
	runnerID uuid.UUID,
	limited bool,
	limitResetsAt *time.Time,
) (*domain.Job, error) {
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
) (*domain.Job, error) {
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
) (*domain.Job, error) {
	job, err := s.JobStore.CancelRoutine(ctx, repoID, routine)
	if err == nil {
		s.w.notify()
	}
	return job, err
}

func (s wakingJobs) ExpireLost(
	ctx context.Context,
	cutoff time.Time,
) ([]domain.Job, error) {
	jobs, err := s.JobStore.ExpireLost(ctx, cutoff)
	if err == nil && len(jobs) > 0 {
		s.w.notify()
	}
	return jobs, err
}
