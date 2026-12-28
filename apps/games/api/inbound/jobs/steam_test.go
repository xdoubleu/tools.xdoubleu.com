package jobs_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/api/inbound/jobs"
)

type fakePlayers struct {
	userIDs []string
	err     error
}

func (f fakePlayers) SteamPlayers(context.Context) ([]string, error) {
	return f.userIDs, f.err
}

type fakeSteamSyncer struct {
	mu       sync.Mutex
	failFor  map[string]bool
	attempts []string
}

func (f *fakeSteamSyncer) SyncUser(_ context.Context, userID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts = append(f.attempts, userID)
	if f.failFor[userID] {
		return errors.New("sync failed")
	}
	return nil
}

func TestSteamJobRunSucceedsWhenOneUserFails(t *testing.T) {
	players := fakePlayers{userIDs: []string{"user-1", "user-2"}, err: nil}
	//nolint:exhaustruct //mu, attempts are zero-value sync.Mutex/nil slice
	syncer := &fakeSteamSyncer{failFor: map[string]bool{"user-1": true}}

	job := jobs.NewSteamJob(players, syncer)
	err := job.Run(t.Context(), slog.Default())

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"user-1", "user-2"}, syncer.attempts)
}

func TestSteamJobRunFailsWhenPlayersFails(t *testing.T) {
	wantErr := errors.New("boom")
	players := fakePlayers{userIDs: nil, err: wantErr}
	//nolint:exhaustruct //mu, attempts are zero-value sync.Mutex/nil slice
	syncer := &fakeSteamSyncer{failFor: nil}

	job := jobs.NewSteamJob(players, syncer)
	err := job.Run(t.Context(), slog.Default())

	require.ErrorIs(t, err, wantErr)
	assert.Empty(t, syncer.attempts)
}
