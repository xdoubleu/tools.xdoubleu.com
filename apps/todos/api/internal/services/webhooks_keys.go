package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
)

const (
	hookKeyTTL  = 10 * time.Minute
	hookStateSz = 32
)

// HookOAuth asks Pocket ID for a person's Todo hook key.
type HookOAuth interface {
	AuthURL(state, verifier string) string
	Exchange(ctx context.Context, code, verifier string) (string, error)
}

// HookKey is a key Pocket ID gave for one person's hook, and the hook it is
// for. The app doesn't keep the key.
type HookKey struct {
	Token string
	Hook  domain.Webhook
}

type pendingHook struct {
	userID    string
	projectID uuid.UUID
	name      string
	verifier  string
	expiresAt time.Time
}

// SetHookOAuth sets the Pocket ID client that makes hook keys.
func (s *TodosService) SetHookOAuth(oauth HookOAuth) {
	s.hookMu.Lock()
	defer s.hookMu.Unlock()
	s.oauth = oauth
}

// StartWebhook returns where the visitor goes to Pocket ID to allow a hook key
// for a new hook in their project.
func (s *TodosService) StartWebhook(
	ctx context.Context,
	userID string,
	projectID uuid.UUID,
	name string,
) (string, error) {
	if projectID == uuid.Nil {
		return "", invalid("projectId is required")
	}
	name, err := validText("name", name, maxNameRunes)
	if err != nil {
		return "", err
	}
	if _, err = s.repo.GetProject(ctx, personalCaller(userID), projectID); err != nil {
		return "", err
	}
	s.hookMu.Lock()
	oauth := s.oauth
	s.hookMu.Unlock()
	if oauth == nil {
		return "", invalid("the webhook could not be made")
	}
	raw := make([]byte, hookStateSz)
	_, _ = rand.Read(raw)
	state := hex.EncodeToString(raw)
	verifier := oauth2.GenerateVerifier()
	s.rememberHook(state, pendingHook{
		userID: userID, projectID: projectID, name: name, verifier: verifier,
		expiresAt: s.now().Add(hookKeyTTL),
	})
	return oauth.AuthURL(state, verifier), nil
}

// FinishWebhook turns Pocket ID's answer into the visitor's hook key and
// records the hook. The answer only counts for whoever started, once and
// before it expires.
func (s *TodosService) FinishWebhook(
	ctx context.Context,
	state, code, userID string,
) (HookKey, error) {
	entry, ok := s.takeHook(state, userID)
	if !ok || code == "" || s.now().After(entry.expiresAt) {
		return HookKey{}, invalid("the webhook could not be made")
	}
	s.hookMu.Lock()
	oauth := s.oauth
	s.hookMu.Unlock()
	if oauth == nil {
		return HookKey{}, invalid("the webhook could not be made")
	}
	token, err := oauth.Exchange(ctx, code, entry.verifier)
	if err != nil || token == "" {
		return HookKey{}, invalid("the webhook could not be made")
	}
	hook, err := s.repo.CreateWebhook(
		ctx, userID, entry.projectID, entry.name,
	)
	if err != nil {
		return HookKey{}, err
	}
	return HookKey{Token: token, Hook: hook}, nil
}

func (s *TodosService) rememberHook(state string, entry pendingHook) {
	s.hookMu.Lock()
	defer s.hookMu.Unlock()
	now := s.now()
	for key, old := range s.pending {
		if now.After(old.expiresAt) {
			delete(s.pending, key)
		}
	}
	s.pending[state] = entry
}

func (s *TodosService) takeHook(state, userID string) (pendingHook, bool) {
	s.hookMu.Lock()
	defer s.hookMu.Unlock()
	entry, ok := s.pending[state]
	if !ok || entry.userID != userID {
		return pendingHook{}, false //nolint:exhaustruct // nothing pending
	}
	delete(s.pending, state)
	return entry, true
}
