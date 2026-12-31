// Package gatewaykeys makes Kobo Gateway update keys through Pocket ID.
package gatewaykeys

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"tools.xdoubleu.com/platform/api/app"
)

const (
	keyTTL  = 10 * time.Minute
	stateSz = 32
)

// ErrGatewayKey is said when a Kobo Gateway key could not be made.
var ErrGatewayKey = app.NewBadRequestError("the Kobo Gateway key could not be made")

// OAuth asks Pocket ID for a person's Kobo Gateway key.
type OAuth interface {
	AuthURL(state, verifier string) string
	Exchange(ctx context.Context, code, verifier string) (string, error)
}

type pendingKey struct {
	userID    string
	verifier  string
	expiresAt time.Time
}

// Service makes Kobo Gateway update keys through Pocket ID. The pending sign-in
// lives in memory only, once and for a few minutes.
type Service struct {
	oauth   OAuth
	now     func() time.Time
	mu      sync.Mutex
	pending map[string]pendingKey
}

// New returns the Kobo Gateway key service, or one that says it is not set up
// when oauth is nil.
func New(oauth OAuth) *Service {
	return &Service{
		oauth: oauth, now: time.Now,
		mu: sync.Mutex{}, pending: map[string]pendingKey{},
	}
}

// Start returns where the visitor goes to Pocket ID to allow a Kobo Gateway key.
func (s *Service) Start(userID string) (string, error) {
	if s.oauth == nil {
		return "", ErrGatewayKey
	}
	raw := make([]byte, stateSz)
	_, _ = rand.Read(raw)
	state := hex.EncodeToString(raw)
	verifier := oauth2.GenerateVerifier()
	s.remember(state, pendingKey{
		userID: userID, verifier: verifier,
		expiresAt: s.now().Add(keyTTL),
	})
	return s.oauth.AuthURL(state, verifier), nil
}

// Finish turns Pocket ID's answer into the visitor's Kobo Gateway key. The
// answer only counts for whoever started, once and before it expires.
func (s *Service) Finish(
	ctx context.Context, state, code, userID string,
) (string, error) {
	entry, ok := s.take(state, userID)
	if !ok || code == "" || s.now().After(entry.expiresAt) {
		return "", ErrGatewayKey
	}
	token, err := s.oauth.Exchange(ctx, code, entry.verifier)
	if err != nil || token == "" {
		return "", ErrGatewayKey
	}
	return token, nil
}

func (s *Service) remember(state string, entry pendingKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for key, old := range s.pending {
		if now.After(old.expiresAt) {
			delete(s.pending, key)
		}
	}
	s.pending[state] = entry
}

func (s *Service) take(state, userID string) (pendingKey, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.pending[state]
	if !ok || entry.userID != userID {
		return pendingKey{}, false //nolint:exhaustruct // nothing pending
	}
	delete(s.pending, state)
	return entry, true
}
