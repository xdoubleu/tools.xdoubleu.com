// Package kobokeys makes Kobo keys through Pocket ID.
package kobokeys

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/platform/api/app"
)

const (
	keyTTL  = 10 * time.Minute
	stateSz = 32
)

// ErrKoboKey is said when a Kobo key could not be made.
var ErrKoboKey = app.NewBadRequestError("the Kobo key could not be made")

// OAuth asks Pocket ID for a person's Kobo key.
type OAuth interface {
	AuthURL(state, verifier string) string
	Exchange(ctx context.Context, code, verifier string) (string, error)
}

// Devices registers the Kobo that is connected.
type Devices interface {
	RegisterKoboDevice(
		ctx context.Context, userID, name, serial string,
	) (domain.KoboDevice, error)
}

type pendingKey struct {
	userID    string
	name      string
	serial    string
	verifier  string
	expiresAt time.Time
}

// Service makes Kobo keys through Pocket ID. The pending sign-in lives in
// memory only, once and for a few minutes.
type Service struct {
	devices Devices
	oauth   OAuth
	now     func() time.Time
	mu      sync.Mutex
	pending map[string]pendingKey
}

// New returns the Kobo key service, or one that says it is not set up when
// oauth is nil.
func New(devices Devices, oauth OAuth) *Service {
	return &Service{
		devices: devices, oauth: oauth, now: time.Now,
		mu: sync.Mutex{}, pending: map[string]pendingKey{},
	}
}

// Start returns where the visitor goes to Pocket ID to allow a Kobo key for
// their Kobo.
func (s *Service) Start(userID, name, serial string) (string, error) {
	if s.oauth == nil {
		return "", ErrKoboKey
	}
	raw := make([]byte, stateSz)
	_, _ = rand.Read(raw)
	state := hex.EncodeToString(raw)
	verifier := oauth2.GenerateVerifier()
	s.remember(state, pendingKey{
		userID: userID, name: name, serial: serial, verifier: verifier,
		expiresAt: s.now().Add(keyTTL),
	})
	return s.oauth.AuthURL(state, verifier), nil
}

// Key is a key Pocket ID gave for one person's Kobo, and the device it is for.
// The app doesn't keep it.
type Key struct {
	Token  string
	Device domain.KoboDevice
}

// Finish turns Pocket ID's answer into the visitor's Kobo key and records the
// device. The answer only counts for whoever started, once and before it expires.
func (s *Service) Finish(
	ctx context.Context, state, code, userID string,
) (Key, error) {
	entry, ok := s.take(state, userID)
	if !ok || code == "" || s.now().After(entry.expiresAt) {
		return Key{}, ErrKoboKey
	}
	token, err := s.oauth.Exchange(ctx, code, entry.verifier)
	if err != nil || token == "" {
		return Key{}, ErrKoboKey
	}
	device, err := s.devices.RegisterKoboDevice(
		ctx, userID, entry.name, entry.serial,
	)
	if err != nil {
		return Key{}, err
	}
	return Key{Token: token, Device: device}, nil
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
