package runner

import (
	"context"
	"errors"
	"time"
)

const (
	// MinLoop is the shortest pause between two calls of a repeating loop.
	MinLoop = time.Second
	// MaxBackoff caps the pause after consecutive failures.
	MaxBackoff = 30 * time.Second
	// BackoffFactor multiplies the pause after each failure.
	BackoffFactor = 2
)

// ErrRevoked ends the daemon: the server no longer accepts its token.
var ErrRevoked = errors.New("device token revoked: pair again with a new code")

// clock is what the loop waits and reads time with, swapped in tests.
type clock struct {
	sleep func(context.Context, time.Duration)
	now   func() time.Time
}

// SleepCtx waits d or until ctx ends.
func SleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}
