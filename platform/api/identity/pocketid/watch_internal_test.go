package pocketid

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/kit/api/logging"
)

var errDown = errors.New("down")

// world is Pocket ID, the stored grants and this app's access in one fake.
type world struct {
	mu      sync.Mutex
	asked   int
	groups  []string
	subject string
	err     error
	delay   time.Duration
	renew   bool

	grants   map[string]StoredGrant
	storeErr error

	granted  []string
	admin    bool
	applied  int
	applyErr error
}

func (w *world) WhoIs(
	ctx context.Context, g Grant, renewed func(Grant) error,
) (Identity, error) {
	w.mu.Lock()
	w.asked++
	delay, err, renew := w.delay, w.err, w.renew
	who := Identity{
		Subject: w.subject, Username: "", Groups: w.groups,
		SignedInAt: time.Time{}, Grant: g,
	}
	w.mu.Unlock()
	if renew {
		next := Grant{AccessToken: "new", RefreshToken: "new", Expiry: time.Time{}}
		if saveErr := renewed(next); saveErr != nil {
			return who, saveErr
		}
	}
	select {
	case <-time.After(delay):
	case <-ctx.Done():
		return who, ctx.Err()
	}
	return who, err
}

func (w *world) GrantOf(_ context.Context, userID string) (StoredGrant, error) {
	if w.storeErr != nil {
		return StoredGrant{}, w.storeErr
	}
	g, ok := w.grants[userID]
	if !ok {
		return g, ErrNoGrant
	}
	return g, nil
}

func (w *world) SaveGrant(
	_ context.Context, userID string, g Grant, at time.Time,
) error {
	if w.storeErr != nil {
		return w.storeErr
	}
	w.grants[userID] = StoredGrant{
		Grant: g, Subject: w.subject, ConfirmedAt: at, Sealed: nil,
	}
	return nil
}

func (w *world) ConfirmGrant(_ context.Context, userID string, at time.Time) error {
	g := w.grants[userID]
	g.ConfirmedAt = at
	w.grants[userID] = g
	return nil
}

func (w *world) ForgetGrant(_ context.Context, userID string, _ StoredGrant) error {
	delete(w.grants, userID)
	return nil
}

func (w *world) SetPersonAccess(
	_ context.Context, _ string, admin bool, granted, _ []string,
) error {
	if w.applyErr != nil {
		return w.applyErr
	}
	w.applied++
	w.admin, w.granted = admin, granted
	return nil
}

// signedIn is someone who signed in just now, in the group food.
func signedIn(t *testing.T) (*world, *Watch) {
	t.Helper()
	w := &world{ //nolint:exhaustruct //zero values are a healthy Pocket ID
		groups: []string{"food"}, subject: "s", grants: map[string]StoredGrant{},
	}
	groups := NewGroupAccess(
		w, func() []string { return []string{"food", "books"} }, func() {},
	)
	watch := NewWatch(w, w, groups, logging.NewNopLogger())
	require.NoError(t, watch.SignedIn(t.Context(), "u", Identity{
		Subject: "s", Username: "", Groups: w.groups, SignedInAt: time.Now(),
		Grant: Grant{AccessToken: "a", RefreshToken: "r", Expiry: time.Time{}},
	}))
	require.Equal(t, []string{"food"}, w.granted)
	return w, watch
}

func TestARemovedGroupCountsWithinSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, watch := signedIn(t)
		require.NoError(t, watch.Confirm(t.Context(), "u"))

		w.groups = []string{AdminGroup}
		require.NoError(t, watch.Confirm(t.Context(), "u"))
		assert.Equal(t, []string{"food"}, w.granted, "asked a moment ago")

		time.Sleep(askEvery)
		require.NoError(t, watch.Confirm(t.Context(), "u"))
		assert.Empty(t, w.granted)
		assert.True(t, w.admin)
	})
}

func TestAnUnchangedAnswerIsNotAppliedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, watch := signedIn(t)
		require.NoError(t, watch.Confirm(t.Context(), "u"))
		applied := w.applied
		for range 30 {
			time.Sleep(askEvery)
			require.NoError(t, watch.Confirm(t.Context(), "u"))
		}
		assert.Equal(t, applied, w.applied)
		assert.Equal(t, 31, w.asked)
		assert.Less(t, time.Since(w.grants["u"].ConfirmedAt), confirmEvery)
	})
}

func TestARefusedPersonLosesEverything(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, watch := signedIn(t)
		w.err = ErrRefused
		require.ErrorIs(t, watch.Confirm(t.Context(), "u"), ErrRefused)
		assert.Empty(t, w.granted)
		assert.NotContains(t, w.grants, "u")
	})
}

func TestARefusalThatCouldNotBeAppliedIsTriedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, watch := signedIn(t)
		w.err, w.applyErr = ErrRefused, errDown
		require.ErrorIs(t, watch.Confirm(t.Context(), "u"), ErrRefused)
		assert.Contains(t, w.grants, "u", "so that the next request asks again")

		w.applyErr = nil
		time.Sleep(askEvery)
		require.ErrorIs(t, watch.Confirm(t.Context(), "u"), ErrRefused)
		assert.Empty(t, w.granted)
	})
}

func TestWithoutPocketIDTheLastAnswerCountsForAWhile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, watch := signedIn(t)
		w.err = errDown
		time.Sleep(trustFor - time.Minute)
		require.NoError(t, watch.Confirm(t.Context(), "u"))
		assert.Equal(t, []string{"food"}, w.granted)

		time.Sleep(time.Minute)
		require.ErrorIs(t, watch.Confirm(t.Context(), "u"), errDown)
		assert.Equal(t, []string{"food"}, w.granted, "closed, not taken away")

		w.err = nil
		time.Sleep(askEvery)
		require.NoError(t, watch.Confirm(t.Context(), "u"))
	})
}

func TestTheWhileSurvivesARestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, _ := signedIn(t)
		w.err = errDown
		again := func() *Watch {
			return NewWatch(w, w, NewGroupAccess(
				w, func() []string { return nil }, func() {},
			), logging.NewNopLogger())
		}
		time.Sleep(time.Minute)
		require.NoError(t, again().Confirm(t.Context(), "u"))
		time.Sleep(trustFor)
		require.ErrorIs(t, again().Confirm(t.Context(), "u"), errDown)
	})
}

func TestAnAnswerAboutSomeoneElseDoesNotCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, watch := signedIn(t)
		w.subject, w.groups = "other", []string{"books", AdminGroup}
		require.NoError(t, watch.Confirm(t.Context(), "u"))
		assert.Equal(t, []string{"food"}, w.granted)
		assert.False(t, w.admin)
	})
}

func TestRequestsAtOnceAskOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, watch := signedIn(t)
		w.delay = time.Second
		var wg sync.WaitGroup
		for range 20 {
			wg.Go(func() { assert.NoError(t, watch.Confirm(t.Context(), "u")) })
		}
		wg.Wait()
		assert.Equal(t, 1, w.asked)
	})
}

func TestASlowPocketIDIsNotWaitedFor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, watch := signedIn(t)
		w.delay = time.Hour
		start := time.Now()
		require.NoError(t, watch.Confirm(t.Context(), "u"))
		assert.Equal(t, askTimeout, time.Since(start))
	})
}

func TestARenewedGrantIsKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, watch := signedIn(t)
		w.renew = true
		require.NoError(t, watch.Confirm(t.Context(), "u"))
		assert.Equal(t, "new", w.grants["u"].RefreshToken)
	})
}

func TestSomeoneWithoutAGrantPasses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, watch := signedIn(t)
		require.NoError(t, watch.Confirm(t.Context(), "agent"))
		assert.Zero(t, w.asked)
	})
}

func TestAnUnreadableGrantClosesTheDoor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, watch := signedIn(t)
		w.storeErr = errDown
		require.ErrorIs(t, watch.Confirm(t.Context(), "u"), errDown)
		require.ErrorIs(t, watch.SignedIn(t.Context(), "u", Identity{
			Subject: "s", Username: "", Groups: nil, SignedInAt: time.Now(),
			Grant: Grant{AccessToken: "", RefreshToken: "", Expiry: time.Time{}},
		}), errDown)
	})
}
