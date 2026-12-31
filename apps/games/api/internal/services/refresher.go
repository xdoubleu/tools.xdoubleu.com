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

// Refresh is how the last refresh of someone's library went.
type Refresh struct {
	Running bool
	Failed  bool
}

// Refresher refreshes one person's library in the background: with many games
// that takes longer than a request may.
type Refresher struct {
	logger  *slog.Logger
	starter Starter
	sync    func(ctx context.Context, userID string) error

	mu        sync.Mutex
	refreshes map[string]Refresh
}

// NewRefresher returns a Refresher that runs sync through starter.
func NewRefresher(
	logger *slog.Logger,
	starter Starter,
	sync func(ctx context.Context, userID string) error,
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
	r.refreshes[userID] = Refresh{Running: true, Failed: false}
	r.starter.Go(ctx, "steam-refresh", func(ctx context.Context) {
		// Failed until it is done, so that a panic counts as well.
		result := Refresh{Running: false, Failed: true}
		defer func() { r.finish(userID, result) }()
		if err := r.sync(ctx, userID); err != nil {
			r.logger.ErrorContext(ctx, "steam refresh failed",
				slog.String("userID", userID), slog.Any("error", err))
			return
		}
		result.Failed = false
	})
}

func (r *Refresher) finish(userID string, result Refresh) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refreshes[userID] = result
}

// State tells how the last refresh went; one from before a restart is unknown.
func (r *Refresher) State(userID string) Refresh {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.refreshes[userID]
}
