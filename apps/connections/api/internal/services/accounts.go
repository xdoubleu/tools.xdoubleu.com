// Package services has the rules for the accounts at other services, and next to
// them those for messages: Slack and mail.
package services

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/oauthconn"
)

// renewBefore keeps an app from getting a token that ends while it is used.
const renewBefore = time.Minute

// Store keeps the accounts, sealed.
type Store interface {
	// Get returns domain.ErrNotConnected when there is none.
	Get(ctx context.Context, key domain.Key) (domain.Account, error)
	Save(
		ctx context.Context, key domain.Key, account domain.Account, by string,
	) error
	// Renew replaces the token by what renew makes of it, with nobody else at the
	// same account meanwhile. On domain.ErrWithdrawn it deletes the account.
	Renew(
		ctx context.Context, key domain.Key,
		renew func(context.Context, *oauth2.Token) (*oauth2.Token, error),
	) (*oauth2.Token, error)
	// Remove deletes the account and returns its last token.
	Remove(ctx context.Context, key domain.Key) (*oauth2.Token, error)
	// List returns the accounts of person, or the platform's for an empty one.
	List(ctx context.Context, person string) ([]domain.Status, error)
	// Personal returns whose accounts there are, without the platform's.
	Personal(ctx context.Context) ([]domain.Key, error)
}

// Site is how to sign in at another service.
type Site interface {
	// SignIn is the address where someone gives permission.
	SignIn(state string) string
	// Finish turns the answer that came back with state into a token.
	Finish(
		ctx context.Context, state string, answer url.Values,
	) (*oauth2.Token, error)
	Renew(ctx context.Context, old *oauth2.Token) (*oauth2.Token, error)
	// Cancel makes the token useless at the service itself.
	Cancel(ctx context.Context, token *oauth2.Token) error
	Scopes() []string
}

// People knows who someone is now, and in which groups.
type People interface {
	Person(ctx context.Context, id string) (domain.Person, error)
	ByEmail(ctx context.Context, email string) (domain.Person, error)
}

// Accounts are the accounts at other services.
type Accounts struct {
	store  Store
	sites  map[domain.Site]Site
	people People
	states *oauthconn.StateStore
	logger *slog.Logger
}

// New returns the rules on what they need. A site that has not been set up is
// missing from sites.
func New(
	store Store, sites map[domain.Site]Site, people People, logger *slog.Logger,
) *Accounts {
	return &Accounts{
		store: store, sites: sites, people: people,
		states: oauthconn.NewStateStore(), logger: logger,
	}
}

// Connection is one service on the page.
type Connection struct {
	Site domain.Site
	// SetUp is whether one can sign in there at all.
	SetUp bool
	// ConnectedAt is nil when there is no account that works.
	ConnectedAt *time.Time
}

// MayConnect reports whether someone in groups has an app that asks for an
// account at site.
func MayConnect(site domain.Site, groups []string) bool {
	return slices.ContainsFunc(access.Connecting(string(site)), func(g string) bool {
		return slices.Contains(groups, g)
	})
}

// Personal lists person's connections: only those that an app of theirs uses.
func (a *Accounts) Personal(
	ctx context.Context, person string, groups []string,
) ([]Connection, error) {
	sites := slices.DeleteFunc(domain.PersonalSites(), func(site domain.Site) bool {
		return !MayConnect(site, groups)
	})
	return a.list(ctx, person, sites)
}

// Platform lists the platform's connections.
func (a *Accounts) Platform(ctx context.Context) ([]Connection, error) {
	return a.list(ctx, "", domain.PlatformSites())
}

func (a *Accounts) list(
	ctx context.Context, person string, sites []domain.Site,
) ([]Connection, error) {
	stored, err := a.store.List(ctx, person)
	if err != nil {
		return nil, err
	}
	found := make([]Connection, 0, len(sites))
	for _, name := range sites {
		connection := Connection{Site: name, SetUp: false, ConnectedAt: nil}
		site, ok := a.sites[name]
		connection.SetUp = ok
		for _, account := range stored {
			if account.Site == name && ok &&
				oauthconn.HasScopes(account.Scopes, site.Scopes()) {
				connection.ConnectedAt = &account.ConnectedAt
			}
		}
		found = append(found, connection)
	}
	return found, nil
}

// Start returns where visitor signs in at the other service.
func (a *Accounts) Start(key domain.Key, visitor string) (string, error) {
	site, ok := a.sites[key.Site]
	if !ok {
		return "", domain.ErrNotSetUp
	}
	return site.SignIn(a.states.New(key.Site, visitor)), nil
}

// Finish stores the account that visitor signed in to. The answer only counts
// for whoever started, once, and for the service where it started.
func (a *Accounts) Finish(
	ctx context.Context, key domain.Key, visitor string, answer url.Values,
) error {
	site, ok := a.sites[key.Site]
	if !ok {
		return domain.ErrNotSetUp
	}
	state := answer.Get("state")
	startedAt, startedBy, ok := a.states.Consume(state)
	if !ok || startedAt != key.Site || startedBy != visitor {
		return domain.ErrSignIn
	}
	token, err := site.Finish(ctx, state, answer)
	if err != nil {
		a.logger.WarnContext(ctx, "signing in elsewhere failed",
			slog.String("site", string(key.Site)), slog.Any("error", err))
		return domain.ErrSignIn
	}
	account := domain.Account{Token: token, Scopes: scopeText(site)}
	if err = a.store.Save(ctx, key, account, visitor); err != nil {
		return err
	}
	a.logger.InfoContext(ctx, "connected", slog.String("site", string(key.Site)))
	return nil
}

// People returns who has a working connection to site and is still in the
// app's group. Only apps listed for that site in apps.json may ask.
func (a *Accounts) People(
	ctx context.Context, app string, site domain.Site,
) ([]string, error) {
	if !access.MayAskFor(app, string(site)) {
		return nil, domain.ErrNotAllowed
	}
	if _, err := domain.PersonalKey(site, "someone"); err != nil {
		return nil, domain.ErrUnknown
	}
	if _, ok := a.sites[site]; !ok {
		return nil, domain.ErrNotConnected
	}
	keys, err := a.store.Personal(ctx)
	if err != nil {
		return nil, err
	}
	people := make([]string, 0, len(keys))
	for _, key := range keys {
		if key.Site != site {
			continue
		}
		err = a.stillHas(ctx, key.Person, app)
		if errors.Is(err, domain.ErrNotConnected) {
			continue
		}
		if err != nil {
			return nil, err
		}
		people = append(people, key.Person)
	}
	return people, nil
}

// Disconnect deletes the account here first, so that it counts right away, and
// then cancels it at the service. It reports whether the service did that.
func (a *Accounts) Disconnect(ctx context.Context, key domain.Key) (bool, error) {
	// Someone who closes the page has not changed their mind.
	ctx = context.WithoutCancel(ctx)
	token, err := a.store.Remove(ctx, key)
	if err != nil {
		return false, err
	}
	a.logger.InfoContext(ctx, "disconnected", slog.String("site", string(key.Site)))
	site, ok := a.sites[key.Site]
	if !ok || token == nil {
		return false, nil
	}
	if err = site.Cancel(ctx, token); err != nil {
		if !errors.Is(err, domain.ErrCannotCancel) {
			a.logger.WarnContext(ctx, "the service did not cancel a token",
				slog.String("site", string(key.Site)), slog.Any("error", err))
		}
		return false, nil
	}
	return true, nil
}

// For returns what app may use now of the account under key: a token, or for
// Steam the account's ID. Never what renews it. Everything that isn't listed in
// apps.json is refused.
func (a *Accounts) For(
	ctx context.Context, app string, key domain.Key,
) (string, error) {
	if !access.MayAskFor(app, string(key.Site)) {
		return "", domain.ErrNotAllowed
	}
	site, ok := a.sites[key.Site]
	if !ok {
		return "", domain.ErrNotConnected
	}
	if key.Person != "" {
		if err := a.stillHas(ctx, key.Person, app); err != nil {
			return "", err
		}
	}
	account, err := a.store.Get(ctx, key)
	if err != nil {
		return "", err
	}
	if !oauthconn.HasScopes(account.Scopes, site.Scopes()) {
		return "", domain.ErrNotConnected
	}
	token := account.Token
	if endsSoon(token) {
		if token, err = a.renew(ctx, key, site); err != nil {
			return "", err
		}
	}
	return token.AccessToken, nil
}

// stillHas asks who is in the app's group now. No answer means no token.
func (a *Accounts) stillHas(ctx context.Context, person, app string) error {
	who, err := a.people.Person(ctx, person)
	if err != nil {
		a.logger.ErrorContext(ctx, "could not ask for someone's groups",
			slog.Any("error", err))
		return domain.ErrUnavailable
	}
	users := access.Of(app).Users
	if users == "" || !slices.Contains(who.Groups, users) {
		return domain.ErrNotConnected
	}
	return nil
}

// DisconnectLeavers disconnects the accounts of people who no longer have any app
// that asks for one: nobody but them could, and they no longer see it. Without a
// clear answer about someone, theirs stay.
func (a *Accounts) DisconnectLeavers(ctx context.Context) error {
	keys, err := a.store.Personal(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, key := range keys {
		who, unclear := a.people.Person(ctx, key.Person)
		if unclear != nil {
			failed = append(failed, unclear)
			continue
		}
		if MayConnect(key.Site, who.Groups) {
			continue
		}
		_, err = a.Disconnect(ctx, key)
		// They may have done it themselves meanwhile.
		if err != nil && !errors.Is(err, domain.ErrNotConnected) {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

func (a *Accounts) renew(
	ctx context.Context, key domain.Key, site Site,
) (*oauth2.Token, error) {
	// The service may have replaced the token already when the app hangs up; not
	// saving it then would lose the account.
	token, err := a.store.Renew(context.WithoutCancel(ctx), key,
		func(ctx context.Context, old *oauth2.Token) (*oauth2.Token, error) {
			if !endsSoon(old) {
				return old, nil // Another request was first.
			}
			return site.Renew(ctx, old)
		})
	switch {
	case err == nil:
		return token, nil
	case errors.Is(err, domain.ErrWithdrawn), errors.Is(err, domain.ErrNotConnected):
		return nil, domain.ErrNotConnected
	}
	a.logger.ErrorContext(ctx, "could not renew a token",
		slog.String("site", string(key.Site)), slog.Any("error", err))
	return nil, domain.ErrUnavailable
}

func endsSoon(token *oauth2.Token) bool {
	return !token.Expiry.IsZero() && time.Until(token.Expiry) < renewBefore
}

func scopeText(site Site) string { return strings.Join(site.Scopes(), " ") }
