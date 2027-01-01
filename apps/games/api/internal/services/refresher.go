package services

import (
	"context"
	"log/slog"
	"sync"
)

// Starter runs work that a request starts but doesn't wait for.
type Starter interface {
	Go(ctx context.Context, name string, fn func(context.Context))
}

// RefreshProgress reports how many games of a refresh are done.
type RefreshProgress func(processed, total int)

// RefreshSync refreshes one person's library, reporting its progress.
type RefreshSync func(
	ctx context.Context, userID string, progress RefreshProgress,
) error

// Refresh is how the last refresh of someone's library went.
type Refresh struct {
	Running bool
	Failed  bool
	// How many games the refresh has read, of how many there are.
	Processed int
	Total     int
}

// Refresher refreshes one person's library in the background: with many games
// that takes longer than a request may.
type Refresher struct {
	logger  *slog.Logger
	starter Starter
	sync    RefreshSync

	mu        sync.Mutex
	refreshes map[string]Refresh
}

// NewRefresher returns a Refresher that runs sync through starter.
func NewRefresher(
	logger *slog.Logger,
	starter Starter,
	sync RefreshSync,
) *Refresher {
	//nolint:exhaustruct // the mutex starts unlocked
	return &Refresher{
		logger: logger, starter: starter, sync: sync,
		refreshes: map[string]Refresh{},
	}
}

// Start refreshes userID's library, unless that is going on already.
func (r *Refresher) Start(ctx context.Context, userID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.refreshes[userID].Running {
		return
	}
	r.refreshes[userID] = Refresh{
		Running: true, Failed: false, Processed: 0, Total: 0,
	}
	r.starter.Go(ctx, "steam-refresh", func(ctx context.Context) {
		// Failed until it is done, so that a panic counts as well.
		failed := true
		defer func() { r.finish(userID, failed) }()
		progress := func(processed, total int) {
			r.setProgress(userID, processed, total)
		}
		if err := r.sync(ctx, userID, progress); err != nil {
			r.logger.ErrorContext(ctx, "steam refresh failed",
				slog.String("userID", userID), slog.Any("error", err))
			return
		}
		failed = false
	})
}

func (r *Refresher) setProgress(userID string, processed, total int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state := r.refreshes[userID]
	if !state.Running {
		return
	}
	state.Processed = processed
	state.Total = total
	r.refreshes[userID] = state
}

func (r *Refresher) finish(userID string, failed bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state := r.refreshes[userID]
	state.Running = false
	state.Failed = failed
	r.refreshes[userID] = state
}

// State tells how the last refresh went; one from before a restart is unknown.
func (r *Refresher) State(userID string) Refresh {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.refreshes[userID]
}
