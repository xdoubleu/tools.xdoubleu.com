//nolint:exhaustruct // stubs and zero values: only the claim path matters
package services

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/jobaccounts"
	"tools.xdoubleu.com/kit/api/database"
)

var errClaimed = errors.New("claimed")

// claimStore counts claim attempts and finds work once ready is set.
type claimStore struct {
	JobStore

	claims atomic.Int32
	ready  atomic.Bool
}

func (c *claimStore) ActiveLimit(context.Context) (*time.Time, error) {
	return nil, nil //nolint:nilnil // no limit is an answer
}

func (c *claimStore) ExpireLost(context.Context, time.Time) ([]domain.Job, error) {
	return nil, nil
}

func (c *claimStore) ExpirePinned(context.Context, time.Time) ([]domain.Job, error) {
	return nil, nil
}

func (c *claimStore) Claim(
	context.Context, uuid.UUID, int, domain.Harness, string, bool,
) (*domain.Job, error) {
	c.claims.Add(1)
	if c.ready.Load() {
		return nil, errClaimed
	}
	return nil, database.ErrResourceNotFound
}

type claimRunners struct{ RunnerStore }

func (claimRunners) Touch(context.Context, uuid.UUID, string) error {
	return nil
}

func (claimRunners) SetMaxJobs(context.Context, uuid.UUID, int) error { return nil }

type claimTasks struct{ TaskStore }

func (claimTasks) NoteAutoPickupOff(context.Context) error { return nil }

func (claimTasks) NextReady(context.Context) (*domain.PickupCandidate, error) {
	return nil, database.ErrResourceNotFound
}

func newClaimService(store *claimStore) *JobService {
	return &JobService{ //nolint:exhaustruct // only the claim path matters
		jobs: store, runners: claimRunners{}, tasks: claimTasks{},
		now: time.Now, wake: &wakeup{}, accounts: jobaccounts.New(nil, nil, store),
	}
}

func claimOnce(s *JobService, hold time.Duration) (*ClaimedJob, error) {
	return s.ClaimJob(
		context.Background(), uuid.New(), 1, domain.HarnessClaudeCode, "", hold)
}

func TestClaimJobLooksAgainOnNotify(t *testing.T) {
	store := &claimStore{}
	s := newClaimService(store)
	done := make(chan error, 1)
	go func() {
		_, err := claimOnce(s, time.Minute)
		done <- err
	}()
	require.Eventually(t, func() bool { return store.claims.Load() == 1 },
		time.Second, time.Millisecond)

	// Nothing is re-queried while nothing changes.
	time.Sleep(50 * time.Millisecond)
	assert.EqualValues(t, 1, store.claims.Load())

	store.ready.Store(true)
	s.wake.notify()
	select {
	case err := <-done:
		require.ErrorIs(t, err, errClaimed)
	case <-time.After(time.Second):
		t.Fatal("a notify did not wake the held claim")
	}
	assert.EqualValues(t, 2, store.claims.Load())
}

func TestClaimJobLooksOnceMoreAtTheDeadline(t *testing.T) {
	store := &claimStore{}
	s := newClaimService(store)
	go func() {
		time.Sleep(20 * time.Millisecond)
		store.ready.Store(true) // no notify: the deadline look must find it
	}()
	_, err := claimOnce(s, 100*time.Millisecond)
	require.ErrorIs(t, err, errClaimed)
	assert.EqualValues(t, 2, store.claims.Load())
}

func TestClaimJobEmptyAfterTheHold(t *testing.T) {
	store := &claimStore{}
	s := newClaimService(store)
	claimed, err := claimOnce(s, 30*time.Millisecond)
	require.NoError(t, err)
	assert.Nil(t, claimed)
	assert.EqualValues(t, 2, store.claims.Load())
}

func TestWakingJobsNotifiesOnCreate(t *testing.T) {
	w := &wakeup{}
	woken := w.channel()
	store := wakingJobs{JobStore: createStore{}, w: w}
	_, err := store.Create(context.Background(), domain.Job{})
	require.NoError(t, err)
	select {
	case <-woken:
	default:
		t.Fatal("create did not notify")
	}
}

type createStore struct{ JobStore }

func (createStore) Create(context.Context, domain.Job) (*domain.Job, error) {
	return &domain.Job{}, nil
}
