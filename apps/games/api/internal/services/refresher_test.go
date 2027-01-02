package services_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/logging"
)

// later keeps the work until the test runs it.
type later struct{ work []func(context.Context) }

func (l *later) Go(_ context.Context, _ string, fn func(context.Context)) {
	l.work = append(l.work, fn)
}

func (l *later) run(ctx context.Context) {
	work := l.work
	l.work = nil
	for _, fn := range work {
		fn(ctx)
	}
}

func TestRefresherRunsOncePerPerson(t *testing.T) {
	starter := &later{work: nil}
	var synced []string
	var fails error
	r := services.NewRefresher(logging.NewNopLogger(), starter,
		func(_ context.Context, userID string, _ services.RefreshProgress) error {
			synced = append(synced, userID)
			return fails
		})

	assert.Equal(t, services.Refresh{
		Running: false, Failed: false, Processed: 0, Total: 0,
	}, r.State("a"))
	r.Start(t.Context(), "a")
	r.Start(t.Context(), "a")
	r.Start(t.Context(), "b")
	assert.True(t, r.State("a").Running)

	starter.run(t.Context())
	assert.Equal(t, []string{"a", "b"}, synced)
	assert.Equal(t, services.Refresh{
		Running: false, Failed: false, Processed: 0, Total: 0,
	}, r.State("a"))

	fails = errors.New("steam is down")
	r.Start(t.Context(), "a")
	starter.run(t.Context())
	assert.Equal(t, services.Refresh{
		Running: false, Failed: true, Processed: 0, Total: 0,
	}, r.State("a"))
	assert.False(t, r.State("b").Failed)

	fails = nil
	r.Start(t.Context(), "a")
	starter.run(t.Context())
	assert.False(t, r.State("a").Failed)
}

func TestRefresherReportsProgress(t *testing.T) {
	starter := &later{work: nil}
	var seen []services.Refresh
	var r *services.Refresher
	r = services.NewRefresher(logging.NewNopLogger(), starter,
		func(_ context.Context, userID string, progress services.RefreshProgress) error {
			progress(1, 3)
			seen = append(seen, r.State(userID))
			progress(3, 3)
			return nil
		})

	r.Start(t.Context(), "a")
	assert.True(t, r.State("a").Running)
	assert.Equal(t, 0, r.State("a").Total)
	starter.run(t.Context())

	require.Len(t, seen, 1)
	assert.True(t, seen[0].Running)
	assert.Equal(t, 1, seen[0].Processed)
	assert.Equal(t, 3, seen[0].Total)
	assert.Equal(t, services.Refresh{
		Running: false, Failed: false, Processed: 3, Total: 3,
	}, r.State("a"))
}

func TestRefresherIgnoresProgressAfterFinish(t *testing.T) {
	starter := &later{work: nil}
	var late services.RefreshProgress
	r := services.NewRefresher(logging.NewNopLogger(), starter,
		func(_ context.Context, _ string, progress services.RefreshProgress) error {
			late = progress
			return nil
		})

	r.Start(t.Context(), "a")
	starter.run(t.Context())
	late(2, 5)
	assert.Equal(t, services.Refresh{
		Running: false, Failed: false, Processed: 0, Total: 0,
	}, r.State("a"))
}

func TestRefresherFailureNamesThePerson(t *testing.T) {
	var logged bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logged, nil))
	starter := &later{work: nil}
	r := services.NewRefresher(logger, starter,
		func(context.Context, string, services.RefreshProgress) error {
			return errors.New("steam is down")
		})

	r.Start(t.Context(), "someone")
	starter.run(t.Context())

	require.True(t, r.State("someone").Failed)
	assert.Contains(t, logged.String(), "userID=someone")
	assert.Contains(t, logged.String(), "steam is down")
}
