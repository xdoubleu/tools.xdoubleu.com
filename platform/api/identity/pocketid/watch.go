package pocketid

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	// askEvery is how long an answer about a person counts, and so how long a
	// removed group keeps working.
	askEvery = 5 * time.Second
	// trustFor is how long the last answer counts while Pocket ID can't be
	// reached. After that nobody gets in.
	trustFor = 15 * time.Minute
	// confirmEvery limits how often an unchanged answer is written down.
	confirmEvery = time.Minute
	askTimeout   = 3 * time.Second
)

var (
	// ErrRefused means Pocket ID no longer lets this app act for the person: the
	// account is disabled or deleted, or its access was withdrawn.
	ErrRefused = errors.New("pocketid: refused")
	// ErrNoGrant means the person never signed in with Pocket ID here.
	ErrNoGrant = errors.New("pocketid: no grant")
)

// Grant is what Pocket ID gave this app to ask about one person.
type Grant struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	Expiry       time.Time `json:"expiry"`
}

// StoredGrant is a person's grant with the account it belongs to and when
// Pocket ID last answered about it.
type StoredGrant struct {
	Grant

	Subject     string
	ConfirmedAt time.Time
	// Sealed is the grant as stored, to recognise it by.
	Sealed []byte
}

// Grants keeps every person's grant.
type Grants interface {
	// GrantOf returns ErrNoGrant when userID has none.
	GrantOf(ctx context.Context, userID string) (StoredGrant, error)
	SaveGrant(ctx context.Context, userID string, g Grant, confirmed time.Time) error
	ConfirmGrant(ctx context.Context, userID string, at time.Time) error
	// ForgetGrant leaves a newer grant alone.
	ForgetGrant(ctx context.Context, userID string, g StoredGrant) error
}

// Directory answers who someone is right now.
type Directory interface {
	// WhoIs returns ErrRefused only when Pocket ID itself says no. renewed is
	// called with a new grant as soon as there is one: the old one stops working.
	WhoIs(ctx context.Context, g Grant, renewed func(Grant) error) (Identity, error)
}

// Watch keeps a person's access what Pocket ID says while they use the apps,
// not only when they sign in.
type Watch struct {
	directory Directory
	grants    Grants
	groups    *GroupAccess
	logger    *slog.Logger
	now       func() time.Time

	asking singleflight.Group
	mu     sync.Mutex
	known  map[string]answer
}

// answer is the last word on one person.
type answer struct {
	askedAt     time.Time
	confirmedAt time.Time
	groups      []string
	// applied tells whether groups are this person's access.
	applied bool
	err     error
}

// NewWatch asks directory about people whose grant is in grants.
func NewWatch(
	directory Directory, grants Grants, groups *GroupAccess, logger *slog.Logger,
) *Watch {
	return &Watch{
		directory: directory, grants: grants, groups: groups, logger: logger,
		now: time.Now, asking: singleflight.Group{}, mu: sync.Mutex{},
		known: map[string]answer{},
	}
}

// Confirm makes userID's access what Pocket ID says now. It returns an error
// when they may not go on. Someone without a grant, such as an agent, passes:
// Pocket ID has no say about them.
func (w *Watch) Confirm(ctx context.Context, userID string) error {
	if a, ok := w.fresh(userID); ok {
		return a.err
	}
	// The answer is shared, so it must not end with the first request's.
	shared := context.WithoutCancel(ctx)
	_, err, _ := w.asking.Do(userID, func() (any, error) {
		if a, ok := w.fresh(userID); ok {
			return nil, a.err
		}
		a := w.ask(shared, userID)
		w.mu.Lock()
		defer w.mu.Unlock()
		w.known[userID] = a
		return nil, a.err
	})
	return err
}

// SignedIn starts from what Pocket ID said at a sign-in.
func (w *Watch) SignedIn(ctx context.Context, userID string, who Identity) error {
	now := w.now()
	if err := w.groups.Apply(ctx, userID, who.Groups); err != nil {
		return err
	}
	if err := w.grants.SaveGrant(ctx, userID, who.Grant, now); err != nil {
		return err
	}
	// The next request asks again, with the new grant.
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.known, userID)
	return nil
}

func (w *Watch) fresh(userID string) (answer, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	a, ok := w.known[userID]
	return a, ok && w.now().Sub(a.askedAt) < askEvery
}

func (w *Watch) ask(ctx context.Context, userID string) answer {
	w.mu.Lock()
	last := w.known[userID]
	w.mu.Unlock()
	now := w.now()
	last.askedAt = now
	last.err = nil

	stored, err := w.grants.GrantOf(ctx, userID)
	if errors.Is(err, ErrNoGrant) {
		return answer{
			askedAt: now, confirmedAt: time.Time{}, groups: nil,
			applied: false, err: nil,
		}
	}
	if err != nil {
		last.err = err
		return last
	}
	if stored.ConfirmedAt.After(last.confirmedAt) {
		last.confirmedAt = stored.ConfirmedAt
	}

	who, err := w.whoIs(ctx, userID, stored)
	switch {
	case errors.Is(err, ErrRefused):
		return w.refuse(ctx, userID, stored, last)
	case err != nil:
		return w.trust(ctx, userID, last, err)
	}
	return w.accept(ctx, userID, stored, last, who)
}

func (w *Watch) whoIs(
	ctx context.Context, userID string, stored StoredGrant,
) (Identity, error) {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	who, err := w.directory.WhoIs(ctx, stored.Grant, func(g Grant) error {
		// Even when the time is up: without it the person has to sign in again.
		return w.grants.SaveGrant(
			context.WithoutCancel(ctx), userID, g, stored.ConfirmedAt,
		)
	})
	if err == nil && who.Subject != stored.Subject {
		return who, errors.New("pocketid: answer about someone else")
	}
	return who, err
}

func (w *Watch) accept(
	ctx context.Context, userID string, stored StoredGrant, a answer, who Identity,
) answer {
	groups := slices.Sorted(slices.Values(who.Groups))
	if !a.applied || !slices.Equal(groups, a.groups) {
		if err := w.groups.Apply(ctx, userID, groups); err != nil {
			a.err = err
			return a
		}
		a.groups, a.applied = groups, true
	}
	a.confirmedAt = a.askedAt
	if a.askedAt.Sub(stored.ConfirmedAt) >= confirmEvery {
		if err := w.grants.ConfirmGrant(ctx, userID, a.askedAt); err != nil {
			w.logger.WarnContext(ctx, "pocket id answer not written down",
				slog.String("userID", userID), slog.Any("error", err))
		}
	}
	return a
}

// refuse takes all access away, also for the old way of signing in.
func (w *Watch) refuse(
	ctx context.Context, userID string, stored StoredGrant, a answer,
) answer {
	w.logger.WarnContext(ctx, "pocket id refused someone",
		slog.String("userID", userID))
	a.err = ErrRefused
	a.groups, a.applied = nil, false
	if err := w.groups.Apply(ctx, userID, nil); err != nil {
		a.err = errors.Join(ErrRefused, err)
		return a
	}
	if err := w.grants.ForgetGrant(ctx, userID, stored); err != nil {
		a.err = errors.Join(ErrRefused, err)
	}
	return a
}

// trust goes by the last answer for a while.
func (w *Watch) trust(
	ctx context.Context, userID string, a answer, cause error,
) answer {
	closed := a.askedAt.Sub(a.confirmedAt) >= trustFor
	w.logger.WarnContext(ctx, "pocket id didn't answer",
		slog.String("userID", userID), slog.Bool("closed", closed),
		slog.Any("error", cause))
	if closed {
		a.err = cause
	}
	return a
}
