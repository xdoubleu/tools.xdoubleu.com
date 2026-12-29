package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"

	"tools.xdoubleu.com/platform/api/app"
)

const (
	calendarKeyTTL  = 10 * time.Minute
	calendarStateSz = 32
)

// ErrCalendarKey is said when a calendar key could not be made.
var ErrCalendarKey = app.NewBadRequestError("the calendar key could not be made")

// CalendarOAuth asks Pocket ID for a person's calendar key.
type CalendarOAuth interface {
	AuthURL(state, verifier string) string
	Exchange(ctx context.Context, code, verifier string) (string, error)
}

// CalendarKey is a key Pocket ID gave for one person's calendar, and the plan
// it was made for. The app doesn't keep it.
type CalendarKey struct {
	Token  string
	PlanID uuid.UUID
}

type pendingCalendarKey struct {
	userID    string
	planID    uuid.UUID
	verifier  string
	expiresAt time.Time
}

// CalendarKeys makes calendar keys through Pocket ID. The pending sign-in lives
// in memory only, once and for a few minutes.
type CalendarKeys struct {
	plans   *PlanService
	oauth   CalendarOAuth
	now     func() time.Time
	mu      sync.Mutex
	pending map[string]pendingCalendarKey
}

// NewCalendarKeys returns the calendar key service, or one that says it is not
// set up when oauth is nil.
func NewCalendarKeys(plans *PlanService, oauth CalendarOAuth) *CalendarKeys {
	return &CalendarKeys{
		plans: plans, oauth: oauth, now: time.Now,
		mu: sync.Mutex{}, pending: map[string]pendingCalendarKey{},
	}
}

// Start returns where the visitor goes to Pocket ID to allow a calendar key for
// their plan.
func (k *CalendarKeys) Start(
	ctx context.Context, planID uuid.UUID, userID string,
) (string, error) {
	if _, err := k.plans.Get(ctx, planID, userID); err != nil {
		return "", err
	}
	if k.oauth == nil {
		return "", ErrCalendarKey
	}
	raw := make([]byte, calendarStateSz)
	_, _ = rand.Read(raw)
	state := hex.EncodeToString(raw)
	verifier := oauth2.GenerateVerifier()
	k.remember(state, pendingCalendarKey{
		userID: userID, planID: planID, verifier: verifier,
		expiresAt: k.now().Add(calendarKeyTTL),
	})
	return k.oauth.AuthURL(state, verifier), nil
}

// Finish turns Pocket ID's answer into the visitor's calendar key. The answer
// only counts for whoever started, once and before it expires.
func (k *CalendarKeys) Finish(
	ctx context.Context, state, code, userID string,
) (CalendarKey, error) {
	entry, ok := k.take(state, userID)
	if !ok || code == "" || k.now().After(entry.expiresAt) {
		return CalendarKey{}, ErrCalendarKey
	}
	token, err := k.oauth.Exchange(ctx, code, entry.verifier)
	if err != nil || token == "" {
		return CalendarKey{}, ErrCalendarKey
	}
	return CalendarKey{Token: token, PlanID: entry.planID}, nil
}

func (k *CalendarKeys) remember(state string, entry pendingCalendarKey) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	for key, old := range k.pending {
		if now.After(old.expiresAt) {
			delete(k.pending, key)
		}
	}
	k.pending[state] = entry
}

func (k *CalendarKeys) take(state, userID string) (pendingCalendarKey, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	entry, ok := k.pending[state]
	if !ok || entry.userID != userID {
		return pendingCalendarKey{}, false //nolint:exhaustruct // nothing pending for them
	}
	delete(k.pending, state)
	return entry, true
}
