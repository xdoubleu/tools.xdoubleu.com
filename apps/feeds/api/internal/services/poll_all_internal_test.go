package services

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/internal/kit/webfetch"
)

type pollAllStore struct {
	feedsStore
	feeds []domain.Feed
}

func (p pollAllStore) ListAll(context.Context) ([]domain.Feed, error) {
	return p.feeds, nil
}

func (p pollAllStore) SetFetchResult(
	context.Context, uuid.UUID, *string, *string, *string,
) (*domain.Feed, error) {
	return nil, errors.New("unused") // skips the health check
}

// slowFetch records the peak number of in-flight fetches.
type slowFetch struct {
	inflight, peak atomic.Int32
}

func newSlowFetch() *slowFetch {
	return &slowFetch{inflight: atomic.Int32{}, peak: atomic.Int32{}}
}

func (f *slowFetch) Get(
	context.Context, string, webfetch.Options,
) (*webfetch.Result, error) {
	n := f.inflight.Add(1)
	defer f.inflight.Add(-1)
	for {
		p := f.peak.Load()
		if n <= p || f.peak.CompareAndSwap(p, n) {
			break
		}
	}
	time.Sleep(50 * time.Millisecond)
	return &webfetch.Result{NotModified: true}, nil //nolint:exhaustruct // test
}

func TestPollAll_OverlapsFeedsAndReportsProgress(t *testing.T) {
	const total = 12
	feeds := make([]domain.Feed, total)
	for i := range feeds {
		feeds[i] = domain.Feed{ID: uuid.New()} //nolint:exhaustruct // test
	}
	fetch := newSlowFetch()
	s := NewFeedService(
		slog.Default(),
		nil,
		pollAllStore{feedsStore: nil, feeds: feeds},
		nil,
		nil,
		fetch,
		"",
		nil,
		nil,
		"",
		nil,
	)

	var mu sync.Mutex
	var seen []int
	err := s.PollAll(context.Background(), slog.Default(),
		func(processed, tot int) {
			assert.Equal(t, total, tot)
			mu.Lock()
			seen = append(seen, processed)
			mu.Unlock()
		})
	require.NoError(t, err)

	assert.Greater(t, fetch.peak.Load(), int32(1))
	assert.LessOrEqual(t, fetch.peak.Load(), int32(pollConcurrency))
	require.Len(t, seen, total)
	for i, v := range seen {
		assert.Equal(t, i+1, v)
	}
}

func TestPollAll_CancelledContext(t *testing.T) {
	feeds := []domain.Feed{{ID: uuid.New()}} //nolint:exhaustruct // test
	s := NewFeedService(
		slog.Default(), nil, pollAllStore{feedsStore: nil, feeds: feeds},
		nil, nil, newSlowFetch(),
		"", nil, nil, "", nil,
	)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, s.PollAll(ctx, slog.Default(), nil), context.Canceled)
}
