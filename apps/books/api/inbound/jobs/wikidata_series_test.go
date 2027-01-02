//nolint:exhaustruct // test fakes
package jobs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/inbound/jobs"
	"tools.xdoubleu.com/common/api/kit/logging"
)

type fakeRefresher struct {
	n     int
	err   error
	limit int
}

func (f *fakeRefresher) Refresh(_ context.Context, limit int) (int, error) {
	f.limit = limit
	return f.n, f.err
}

func TestWikidataSeriesJob(t *testing.T) {
	r := &fakeRefresher{n: 3, err: errors.New("boom")}
	j := jobs.NewWikidataSeriesJob(r)

	err := j.Run(context.Background(), logging.NewNopLogger())

	require.ErrorContains(t, err, "boom")
	assert.Positive(t, r.limit)
	assert.Equal(t, "books-wikidata-series", j.ID())
	assert.Positive(t, j.RunEvery())
	assert.Greater(t, j.RunDeadline(), j.RunEvery()/100)
}

func TestWikidataSeriesJob_PausesAfterRepeatedFailures(t *testing.T) {
	r := &fakeRefresher{err: errors.New("boom")}
	j := jobs.NewWikidataSeriesJob(r)
	ctx := context.Background()

	require.Error(t, j.Run(ctx, logging.NewNopLogger()))
	require.Error(t, j.Run(ctx, logging.NewNopLogger()))
	r.limit = 0
	require.NoError(t, j.Run(ctx, logging.NewNopLogger()))
	assert.Zero(t, r.limit, "paused run must not refresh")
}

func TestWikidataSeriesJob_SuccessResetsFailures(t *testing.T) {
	r := &fakeRefresher{err: errors.New("boom")}
	j := jobs.NewWikidataSeriesJob(r)
	ctx := context.Background()

	require.Error(t, j.Run(ctx, logging.NewNopLogger()))
	r.err = nil
	require.NoError(t, j.Run(ctx, logging.NewNopLogger()))
	r.err = errors.New("boom")
	require.Error(t, j.Run(ctx, logging.NewNopLogger()))
	require.Error(t, j.Run(ctx, logging.NewNopLogger()))
}
