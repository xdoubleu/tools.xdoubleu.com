package jobloop_test

import (
	"sync"
	"time"
)

// countingActivity is the host's job count without the keep-awake process.
type countingActivity struct {
	mu sync.Mutex
	n  int
}

func newCountingActivity() *countingActivity {
	return &countingActivity{mu: sync.Mutex{}, n: 0}
}

func (a *countingActivity) Begin() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.n++
	return nil
}

func (a *countingActivity) End() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.n--
}

func (a *countingActivity) Idle() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.n == 0
}

func (a *countingActivity) Reconcile(live int) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.n <= live {
		return 0
	}
	dropped := a.n - live
	a.n = live
	return dropped
}

func (a *countingActivity) BeginVM() {}

func (a *countingActivity) EndVM() {}

// ticking is a clock that moves a minute per read, so a few loops pass an hour.
func ticking() func() time.Time {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	return func() time.Time {
		now = now.Add(time.Minute)
		return now
	}
}
