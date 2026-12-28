package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/games/api/internal/services"
	"tools.xdoubleu.com/kit/api/logging"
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
		func(_ context.Context, userID string) error {
			synced = append(synced, userID)
			return fails
		})

	assert.Equal(t, services.Refresh{Running: false, Failed: false}, r.State("a"))
	r.Start(t.Context(), "a")
	r.Start(t.Context(), "a")
	r.Start(t.Context(), "b")
	assert.True(t, r.State("a").Running)

	starter.run(t.Context())
	assert.Equal(t, []string{"a", "b"}, synced)
	assert.Equal(t, services.Refresh{Running: false, Failed: false}, r.State("a"))

	fails = errors.New("steam is down")
	r.Start(t.Context(), "a")
	starter.run(t.Context())
	assert.Equal(t, services.Refresh{Running: false, Failed: true}, r.State("a"))
	assert.False(t, r.State("b").Failed)

	fails = nil
	r.Start(t.Context(), "a")
	starter.run(t.Context())
	assert.False(t, r.State("a").Failed)
}
