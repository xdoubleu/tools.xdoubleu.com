package local

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"sync"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/services"
)

const (
	// TokenLife is how long a job's board token works before the runner mints
	// another; the account ending revokes it sooner.
	TokenLife = 10 * time.Minute

	secretBytes   = 32
	clientIDBytes = 4
)

// JobAccounts is the board account each running job has: a client id and secret
// the runner trades for a short-lived token, scoped to the job's task. Ending the
// job revokes both. Accounts live in memory, since a restart ends the jobs they
// belong to (services.JobAccounts, adr-0039).
type JobAccounts struct {
	mu       sync.Mutex
	byClient map[string]*jobAccount
	byJob    map[uuid.UUID]*jobAccount
	byUser   map[uuid.UUID]*jobAccount
	tokens   map[string]token
	now      func() time.Time
}

type jobAccount struct {
	client  string
	secret  string
	user    uuid.UUID
	scope   services.JobScope
	revoked bool
}

type token struct {
	account *jobAccount
	expires time.Time
}

var _ services.JobAccounts = (*JobAccounts)(nil)

// NewJobAccounts is an empty set of accounts.
func NewJobAccounts() *JobAccounts {
	return &JobAccounts{
		mu:       sync.Mutex{},
		byClient: map[string]*jobAccount{},
		byJob:    map[uuid.UUID]*jobAccount{},
		byUser:   map[uuid.UUID]*jobAccount{},
		tokens:   map[string]token{},
		now:      time.Now,
	}
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CreateForJob implements services.JobAccounts.
func (a *JobAccounts) CreateForJob(
	_ context.Context, _, _ string, scope services.JobScope,
) (string, string, error) {
	suffix, err := randomHex(clientIDBytes)
	if err != nil {
		return "", "", err
	}
	secret, err := randomHex(secretBytes)
	if err != nil {
		return "", "", err
	}
	acc := &jobAccount{
		client: "job-" + suffix, secret: secret, user: uuid.New(), scope: scope,
		revoked: false,
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.byClient[acc.client] = acc
	a.byJob[scope.JobID] = acc
	a.byUser[acc.user] = acc
	return acc.client, secret, nil
}

// RevokeForJob implements services.JobAccounts: the secret and every token minted
// from it stop working.
func (a *JobAccounts) RevokeForJob(_ context.Context, jobID uuid.UUID) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	acc := a.byJob[jobID]
	if acc == nil {
		return nil
	}
	acc.revoked, acc.secret = true, ""
	for tok, t := range a.tokens {
		if t.account == acc {
			delete(a.tokens, tok)
		}
	}
	return nil
}

// ActiveJobs implements services.JobAccounts.
func (a *JobAccounts) ActiveJobs(context.Context) ([]uuid.UUID, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []uuid.UUID
	for id, acc := range a.byJob {
		if !acc.revoked {
			out = append(out, id)
		}
	}
	return out, nil
}

// ScopeOf implements services.JobAccounts.
func (a *JobAccounts) ScopeOf(
	_ context.Context, userID uuid.UUID,
) (*services.JobScope, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	acc := a.byUser[userID]
	if acc == nil {
		return nil, nil //nolint:nilnil // not a job's account
	}
	scope := acc.scope
	return &scope, nil
}

// UserForJob implements services.JobAccounts.
func (a *JobAccounts) UserForJob(
	_ context.Context, jobID uuid.UUID,
) (uuid.UUID, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	acc := a.byJob[jobID]
	if acc == nil {
		return uuid.Nil, false, nil
	}
	return acc.user, true, nil
}

// OwnerNames implements services.JobAccounts: the one person at the board owns
// every account, and is not named.
func (a *JobAccounts) OwnerNames(
	context.Context, []uuid.UUID,
) (map[uuid.UUID]string, error) {
	return map[uuid.UUID]string{}, nil
}

// Mint trades a client's secret for a token and its life, or reports false for an
// unknown client, a wrong secret or a revoked account.
func (a *JobAccounts) Mint(client, secret string) (string, time.Duration, bool) {
	value, err := randomHex(secretBytes)
	if err != nil {
		return "", 0, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	acc := a.byClient[client]
	if acc == nil || acc.revoked ||
		subtle.ConstantTimeCompare([]byte(secret), []byte(acc.secret)) != 1 {
		return "", 0, false
	}
	a.tokens[value] = token{account: acc, expires: a.now().Add(TokenLife)}
	return value, TokenLife, true
}

// UserOf is the account's user a live token belongs to; expired tokens are
// dropped.
func (a *JobAccounts) UserOf(tok string) (uuid.UUID, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t, ok := a.tokens[tok]
	if !ok {
		return uuid.Nil, false
	}
	if !a.now().Before(t.expires) || t.account.revoked {
		delete(a.tokens, tok)
		return uuid.Nil, false
	}
	return t.account.user, true
}
