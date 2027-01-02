//nolint:exhaustive,exhaustruct // test inputs set only fields under test
package services_test

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/apps/connections/api/internal/services"
)

func newAccounts(
	store *fakeStore, sites map[domain.Site]services.Site, people *fakePeople,
) *services.Accounts {
	return services.New(store, sites, people, testLogger())
}

func TestPersonalAndPlatformConnections(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	store := newFakeStore()
	store.statuses["u1"] = []domain.Status{
		{Site: domain.Steam, Scopes: "read write", ConnectedAt: now},
	}
	store.statuses[""] = []domain.Status{
		{Site: domain.GitHub, Scopes: "repo", ConnectedAt: now},
		{Site: domain.Sentry, Scopes: "wrong", ConnectedAt: now},
	}
	steam := &fakeSite{scopes: []string{"read", "write"}}
	github := &fakeSite{scopes: []string{"repo"}}
	sites := map[domain.Site]services.Site{
		domain.Steam: steam, domain.GitHub: github,
	}
	s := newAccounts(store, sites, newFakePeople())

	personal, err := s.Personal(ctx, "u1", []string{"games"})
	require.NoError(t, err)
	require.Len(t, personal, 1)
	assert.Equal(t, domain.Steam, personal[0].Site)
	assert.True(t, personal[0].SetUp)
	require.NotNil(t, personal[0].ConnectedAt)
	assert.Equal(t, now, *personal[0].ConnectedAt)

	personal, err = s.Personal(ctx, "u1", []string{"polls"})
	require.NoError(t, err)
	assert.Empty(t, personal)

	plain := newAccounts(store, map[domain.Site]services.Site{}, newFakePeople())
	platform, err := plain.Platform(ctx)
	require.NoError(t, err)
	require.Len(t, platform, 2)
	assert.Equal(t, domain.GitHub, platform[0].Site)
	assert.False(t, platform[0].SetUp)
	assert.Nil(t, platform[0].ConnectedAt)
	assert.Equal(t, domain.Sentry, platform[1].Site)
	assert.False(t, platform[1].SetUp)
	assert.Nil(t, platform[1].ConnectedAt)

	store.listErr = errors.New("boom")
	_, err = s.Platform(ctx)
	require.Error(t, err)
}

func TestStartAndFinishConnection(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	steam := &fakeSite{
		scopes: []string{"read", "write"},
		finish: &oauth2.Token{AccessToken: "token-1"},
	}
	s := newAccounts(store, map[domain.Site]services.Site{
		domain.Steam: steam,
	}, newFakePeople())

	key, err := domain.PersonalKey(domain.Steam, "u1")
	require.NoError(t, err)
	_, err = s.Start(domain.Key{Site: "missing", Person: "u1"}, "u1")
	require.ErrorIs(t, err, domain.ErrNotSetUp)

	address, err := s.Start(key, "u1")
	require.NoError(t, err)
	require.NotEmpty(t, steam.state)
	assert.Contains(t, address, steam.state)

	state := steam.state
	answer := url.Values{"state": {state}, "code": {"c"}}
	require.ErrorIs(t, s.Finish(ctx, key, "someone-else", answer),
		domain.ErrSignIn)
	require.ErrorIs(t, s.Finish(ctx, key, "u1", answer), domain.ErrSignIn)

	// A fresh answer succeeds and stores the token with the site's scopes.
	_, err = s.Start(key, "u1")
	require.NoError(t, err)
	require.NoError(t, s.Finish(ctx, key, "u1", url.Values{
		"state": {steam.state}, "code": {"c"},
	}))
	account, ok := store.accounts[key]
	require.True(t, ok)
	assert.Equal(t, "token-1", account.Token.AccessToken)
	assert.Equal(t, "read write", account.Scopes)
	assert.Equal(t, []domain.Key{key}, store.saved)

	_, err = s.Start(key, "u1")
	require.NoError(t, err)
	state = steam.state
	steam.finishErr = errors.New("denied")
	require.ErrorIs(t, s.Finish(ctx, key, "u1", url.Values{
		"state": {state},
	}), domain.ErrSignIn)
	steam.finishErr = nil

	steam.finish = &oauth2.Token{AccessToken: "token-2"}
	store.saveErr = errors.New("boom")
	_, err = s.Start(key, "u1")
	require.NoError(t, err)
	err = s.Finish(ctx, key, "u1", url.Values{
		"state": {steam.state}, "code": {"c"},
	})
	require.Error(t, err)
	err = s.Finish(ctx, domain.Key{Site: "missing", Person: "u1"},
		"u1", url.Values{})
	require.ErrorIs(t, err, domain.ErrNotSetUp)
}

func TestPeopleForSite(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	people := newFakePeople()
	people.people["u1"] = domain.Person{ID: "u1", Groups: []string{"games"}}
	people.people["u2"] = domain.Person{ID: "u2", Groups: []string{"polls"}}
	store.keys = []domain.Key{
		{Site: domain.Steam, Person: "u1"},
		{Site: domain.Steam, Person: "u2"},
		{Site: domain.Steam, Person: "u3"},
	}
	s := newAccounts(store, map[domain.Site]services.Site{
		domain.Steam: &fakeSite{scopes: nil},
	}, people)

	_, err := s.People(ctx, "polls", domain.Steam)
	require.ErrorIs(t, err, domain.ErrNotAllowed)
	_, err = s.People(ctx, "alerts", domain.GitHub)
	require.ErrorIs(t, err, domain.ErrUnknown)

	withoutSite := newAccounts(store, map[domain.Site]services.Site{},
		newFakePeople())
	_, err = withoutSite.People(ctx, "games", domain.Steam)
	require.ErrorIs(t, err, domain.ErrNotConnected)

	people.people["u3"] = domain.Person{ID: "u3", Groups: []string{"games"}}
	got, err := s.People(ctx, "games", domain.Steam)
	require.NoError(t, err)
	assert.Equal(t, []string{"u1", "u3"}, got)

	peopleErr := newFakePeople()
	peopleErr.err = errors.New("boom")
	_, err = newAccounts(store, map[domain.Site]services.Site{
		domain.Steam: &fakeSite{scopes: nil},
	}, peopleErr).People(ctx, "games", domain.Steam)
	require.ErrorIs(t, err, domain.ErrUnavailable)

	store.personalErr = errors.New("boom")
	_, err = s.People(ctx, "games", domain.Steam)
	require.Error(t, err)
}

//nolint:funlen // one flow covers reading, renewing and disconnecting accounts
func TestDisconnectAndFor(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	people := newFakePeople()
	people.people["u1"] = domain.Person{ID: "u1", Groups: []string{"games"}}
	people.byEmail["u1@example.com"] = domain.Person{
		ID: "u1", Email: "u1@example.com", Groups: []string{"games"},
	}
	steam := &fakeSite{
		scopes: []string{"read"},
		renewToken: &oauth2.Token{
			AccessToken: "new",
			Expiry:      time.Now().Add(30 * time.Second),
		},
	}
	s := newAccounts(store, map[domain.Site]services.Site{
		domain.Steam: steam,
	}, people)
	key, err := domain.PersonalKey(domain.Steam, "u1")
	require.NoError(t, err)
	account := domain.Account{
		Token: &oauth2.Token{AccessToken: "old"}, Scopes: "read",
	}
	store.accounts[key] = account

	got, err := s.For(ctx, "games", key)
	require.NoError(t, err)
	assert.Equal(t, "old", got)
	assert.False(t, store.renewInvoked)

	_, err = s.For(ctx, "polls", key)
	require.ErrorIs(t, err, domain.ErrNotAllowed)
	without := newAccounts(store, map[domain.Site]services.Site{},
		newFakePeople())
	_, err = without.For(ctx, "alerts", domain.Key{Site: domain.GitHub})
	require.ErrorIs(t, err, domain.ErrNotConnected)
	people.err = errors.New("boom")
	_, err = s.For(ctx, "games", key)
	require.ErrorIs(t, err, domain.ErrUnavailable)
	people.err = nil
	people.people["u1"] = domain.Person{ID: "u1", Groups: []string{"polls"}}
	_, err = s.For(ctx, "games", key)
	require.ErrorIs(t, err, domain.ErrNotConnected)
	people.people["u1"] = domain.Person{ID: "u1", Groups: []string{"games"}}
	store.accounts[key] = domain.Account{
		Token: &oauth2.Token{AccessToken: "old"}, Scopes: "wrong",
	}
	_, err = s.For(ctx, "games", key)
	require.ErrorIs(t, err, domain.ErrNotConnected)
	store.accounts[key] = domain.Account{
		Token: &oauth2.Token{
			AccessToken: "old", Expiry: time.Now().Add(30 * time.Second),
		},
		Scopes: "read",
	}
	got, err = s.For(ctx, "games", key)
	require.NoError(t, err)
	assert.Equal(t, "new", got)
	assert.True(t, store.renewInvoked)
	assert.Equal(t, "old", steam.renewed.AccessToken)

	store.renewErr = domain.ErrWithdrawn
	_, err = s.For(ctx, "games", key)
	require.ErrorIs(t, err, domain.ErrNotConnected)
	store.renewErr = errors.New("boom")
	_, err = s.For(ctx, "games", key)
	require.ErrorIs(t, err, domain.ErrUnavailable)
	store.renewErr = nil

	// Platform keys don't check the person's app groups.
	platformKey, err := domain.PlatformKey(domain.GitHub)
	require.NoError(t, err)
	store.accounts[platformKey] = domain.Account{
		Token: &oauth2.Token{AccessToken: "gh"}, Scopes: "repo",
	}
	platform := newAccounts(store, map[domain.Site]services.Site{
		domain.GitHub: &fakeSite{scopes: []string{"repo"}},
	}, newFakePeople())
	got, err = platform.For(ctx, "alerts", platformKey)
	require.NoError(t, err)
	assert.Equal(t, "gh", got)

	// Disconnect.
	otherKey, err := domain.PersonalKey(domain.Steam, "u2")
	require.NoError(t, err)
	store.accounts[key] = account
	ok, err := s.Disconnect(ctx, key)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "old", steam.cancelled.AccessToken)
	steam.cancelErr = domain.ErrCannotCancel
	store.accounts[key] = account
	ok, err = s.Disconnect(ctx, key)
	require.NoError(t, err)
	assert.False(t, ok)
	steam.cancelErr = errors.New("service error")
	store.accounts[key] = account
	ok, err = s.Disconnect(ctx, key)
	require.NoError(t, err)
	assert.False(t, ok)
	steam.cancelErr = nil
	store.removeErr = errors.New("remove failed")
	_, err = s.Disconnect(ctx, otherKey)
	require.ErrorContains(t, err, "remove failed")
	store.removeErr = nil
	ok, err = s.Disconnect(ctx, domain.Key{Site: "missing"})
	require.NoError(t, err)
	assert.False(t, ok)

	// Token refresh callback returns the old token when it is still fresh.
	store.accounts[key] = account
	fresh := &oauth2.Token{AccessToken: "fresh"}
	returned, err := store.Renew(ctx, key,
		func(_ context.Context, old *oauth2.Token) (*oauth2.Token, error) {
			assert.Equal(t, "old", old.AccessToken)
			return fresh, nil
		})
	require.NoError(t, err)
	assert.Equal(t, fresh, returned)
}

func TestDisconnectLeavers(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	people := newFakePeople()
	steam := &fakeSite{scopes: []string{"read"}}
	s := newAccounts(store, map[domain.Site]services.Site{
		domain.Steam: steam,
	}, people)

	leaver := domain.Key{Site: domain.Steam, Person: "leaver"}
	stayer := domain.Key{Site: domain.Steam, Person: "stayer"}
	store.keys = []domain.Key{leaver, stayer}
	account := domain.Account{
		Token: &oauth2.Token{AccessToken: "old"}, Scopes: "read",
	}
	store.accounts[leaver] = account
	people.people["leaver"] = domain.Person{
		ID: "leaver", Groups: []string{"polls"},
	}
	people.people["stayer"] = domain.Person{
		ID: "stayer", Groups: []string{"games"},
	}
	require.NoError(t, s.DisconnectLeavers(ctx))
	assert.Contains(t, store.removed, leaver)
	assert.NotContains(t, store.removed, stayer)

	store.removed = nil
	store.keys = []domain.Key{leaver}
	store.accounts[leaver] = account
	store.removeErr = errors.New("remove failed")
	require.ErrorContains(t, s.DisconnectLeavers(ctx), "remove failed")
	store.removeErr = nil

	store.keys = []domain.Key{stayer}
	people.err = errors.New("identity down")
	require.ErrorContains(t, s.DisconnectLeavers(ctx), "identity down")
	people.err = nil

	store.keys = []domain.Key{leaver}
	store.accounts[leaver] = account
	store.removeErr = domain.ErrNotConnected
	require.NoError(t, s.DisconnectLeavers(ctx))
	store.removeErr = nil

	store.personalErr = errors.New("keys failed")
	require.ErrorContains(t, s.DisconnectLeavers(ctx), "keys failed")
}

func TestScopeTextJoinsSiteScopes(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	steam := &fakeSite{
		scopes: []string{"read", "write"},
		finish: &oauth2.Token{AccessToken: "token"},
	}
	s := newAccounts(store, map[domain.Site]services.Site{
		domain.Steam: steam,
	}, newFakePeople())
	key, err := domain.PersonalKey(domain.Steam, "u1")
	require.NoError(t, err)
	_, err = s.Start(key, "u1")
	require.NoError(t, err)
	require.NoError(t, s.Finish(ctx, key, "u1", url.Values{
		"state": {steam.state}, "code": {"c"},
	}))
	assert.Equal(t, "read write", store.accounts[key].Scopes)
}
