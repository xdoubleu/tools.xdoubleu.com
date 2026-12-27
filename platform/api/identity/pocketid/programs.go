package pocketid

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"tools.xdoubleu.com/platform/api/domain"
)

const (
	readScope  = ":read"
	writeScope = ":write"

	openIDScope        = "openid"
	groupsScope        = "groups"
	offlineAccessScope = "offline_access"
)

// ProgramToken is what a program's access token itself says, checked against
// Pocket ID's signature, this address and its end date.
type ProgramToken struct {
	Subject string
	Scopes  []string
	Expiry  time.Time
}

// ProgramDirectory reads a program's token and asks who it acts for.
type ProgramDirectory interface {
	ReadToken(ctx context.Context, raw string) (ProgramToken, error)
	// WhoGave returns ErrRefused when the token no longer counts: the person
	// withdrew the program's access or a permission, or may not sign in any more.
	WhoGave(ctx context.Context, raw string) (Identity, error)
}

// People finds the active user behind a Pocket ID account.
type People interface {
	ActiveUser(ctx context.Context, userID string) (*domain.User, error)
}

// Programs lets programs act for a person: never more than the person may do, and
// only what they allowed the program on Pocket ID's consent screen.
type Programs struct {
	directory ProgramDirectory
	links     Links
	people    People
	apps      func() []string
	logger    *slog.Logger

	asking singleflight.Group
	mu     sync.Mutex
	known  map[[sha256.Size]byte]programAnswer
}

// programAnswer is the last thing Pocket ID said about a token.
type programAnswer struct {
	askedAt     time.Time
	confirmedAt time.Time
	expiry      time.Time
	who         Identity
	err         error
}

// NewPrograms calls apps every time, because the apps start later.
func NewPrograms(
	directory ProgramDirectory, links Links, people People,
	apps func() []string, logger *slog.Logger,
) *Programs {
	return &Programs{
		directory: directory, links: links, people: people, apps: apps,
		logger: logger, asking: singleflight.Group{}, mu: sync.Mutex{},
		known: map[[sha256.Size]byte]programAnswer{},
	}
}

// Scopes are all permissions a program can ask for. Pocket ID needs the same list.
func (p *Programs) Scopes() []string {
	scopes := []string{openIDScope, groupsScope, offlineAccessScope}
	for _, app := range p.apps() {
		scopes = append(scopes, app+readScope, app+writeScope)
	}
	for _, app := range domain.ManagedApps() {
		scopes = append(scopes, domain.AdminGrant(app)+writeScope)
	}
	return append(scopes, AdminGroup+readScope)
}

// ResolveToken returns the person a program acts for, with only what both the
// person's groups and the program's permissions allow.
func (p *Programs) ResolveToken(ctx context.Context, raw string) (*domain.User, error) {
	token, err := p.directory.ReadToken(ctx, raw)
	if err != nil {
		return nil, err
	}
	// Without these Pocket ID can't tell who it is and what they may do.
	for _, needed := range []string{openIDScope, groupsScope} {
		if !slices.Contains(token.Scopes, needed) {
			return nil, fmt.Errorf("%w: the program needs %s", ErrRefused, needed)
		}
	}
	a := p.ask(ctx, raw, token)
	if a.err != nil {
		return nil, a.err
	}
	userID, err := p.links.UserFor(ctx, token.Subject)
	if err != nil {
		return nil, err
	}
	user, err := p.people.ActiveUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	limited := *user
	p.limit(&limited, a.who.Groups, token.Scopes)
	return &limited, nil
}

func (p *Programs) limit(user *domain.User, groups, scopes []string) {
	user.Program = true
	user.Role = domain.RoleUser
	user.AppAccess, user.WriteAccess = []string{}, []string{}
	for _, app := range p.apps() {
		if !slices.Contains(groups, app) {
			continue
		}
		write := slices.Contains(scopes, app+writeScope)
		if write {
			user.WriteAccess = append(user.WriteAccess, app)
		}
		if write || slices.Contains(scopes, app+readScope) {
			user.AppAccess = append(user.AppAccess, app)
		}
	}
	for _, app := range domain.ManagedApps() {
		grant := domain.AdminGrant(app)
		if slices.Contains(groups, grant) && slices.Contains(scopes, grant+writeScope) {
			user.AppAccess = append(user.AppAccess, grant)
		}
	}
	if slices.Contains(groups, AdminGroup) &&
		slices.Contains(scopes, AdminGroup+readScope) {
		user.Role = domain.RoleAdmin
	}
}

// ask returns a recent answer, or asks Pocket ID once for all requests waiting.
func (p *Programs) ask(ctx context.Context, raw string, t ProgramToken) programAnswer {
	key := sha256.Sum256([]byte(raw))
	if a, ok := p.fresh(key); ok {
		return a
	}
	result, _, _ := p.asking.Do(string(key[:]), func() (any, error) {
		if a, ok := p.fresh(key); ok {
			return a, nil
		}
		// One caller hanging up must not fail the others.
		a := p.askPocketID(context.WithoutCancel(ctx), raw, t, p.last(key))
		p.remember(key, a)
		return a, nil
	})
	a, _ := result.(programAnswer)
	return a
}

func (p *Programs) askPocketID(
	ctx context.Context, raw string, t ProgramToken, last programAnswer,
) programAnswer {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	now := time.Now()
	who, err := p.directory.WhoGave(ctx, raw)
	if err == nil && who.Subject != t.Subject {
		err = fmt.Errorf("%w: answer about someone else", ErrRefused)
	}
	last.askedAt, last.expiry, last.err = now, t.Expiry, nil
	switch {
	case err == nil:
		last.confirmedAt, last.who = now, who
	case errors.Is(err, ErrRefused):
		// Also after a restart of Pocket ID: a refused token gets no second life.
		last.confirmedAt, last.err = time.Time{}, err
	case now.Sub(last.confirmedAt) >= trustFor:
		last.err = err
	default:
		p.logger.WarnContext(ctx, "pocket id didn't answer about a program",
			slog.Any("error", err))
	}
	return last
}

func (p *Programs) last(key [sha256.Size]byte) programAnswer {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.known[key]
}

func (p *Programs) fresh(key [sha256.Size]byte) (programAnswer, bool) {
	a := p.last(key)
	return a, !a.askedAt.IsZero() && time.Since(a.askedAt) < askEvery
}

// remember also drops the tokens that have ended.
func (p *Programs) remember(key [sha256.Size]byte, a programAnswer) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for k, old := range p.known {
		if now.After(old.expiry) {
			delete(p.known, k)
		}
	}
	p.known[key] = a
}
