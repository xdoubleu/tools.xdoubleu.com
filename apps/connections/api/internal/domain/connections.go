// Package domain has the rules of Connections that need nothing else.
package domain

import (
	"errors"
	"slices"
	"time"

	"golang.org/x/oauth2"

	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

// What can go wrong. The texts are for whoever asked, so they tell no details.
var (
	ErrUnknown      = errors.New("there is no such connection")
	ErrNotAllowed   = errors.New("this connection is not for you")
	ErrNotConnected = errors.New("not connected")
	ErrNotSetUp     = errors.New("this service has not been set up yet")
	ErrSignIn       = errors.New("signing in at the other service did not work")
	ErrUnavailable  = errors.New("could not check this now, try again later")
	// ErrWithdrawn means that the other service no longer accepts the account.
	ErrWithdrawn = errors.New("withdrawn at the other service")
	// ErrCannotCancel means that only the person can cancel it, over there.
	ErrCannotCancel = errors.New("this service has no way to cancel a token")
)

// Site is another service where someone has an account.
type Site = shareddomain.OAuthProvider

// The services with one account for the whole platform, and those with one for
// each person.
const (
	GitHub  = shareddomain.OAuthProviderGithub
	Sentry  = shareddomain.OAuthProviderSentry
	Todoist = shareddomain.OAuthProviderTodoist
	Steam   = Site("steam")
)

// PlatformSites are the ones only an admin connects.
func PlatformSites() []Site { return []Site{GitHub, Sentry} }

// PersonalSites are the ones everybody connects for themselves.
func PersonalSites() []Site { return []Site{Steam, Todoist} }

// Key is whose account at which service.
type Key struct {
	Site Site
	// Person is empty for the platform's account.
	Person string
}

// PlatformKey is the platform's account at site.
func PlatformKey(site Site) (Key, error) {
	if !slices.Contains(PlatformSites(), site) {
		return Key{}, ErrUnknown
	}
	return Key{Site: site, Person: ""}, nil
}

// PersonalKey is the account of person at site.
func PersonalKey(site Site, person string) (Key, error) {
	if person == "" || !slices.Contains(PersonalSites(), site) {
		return Key{}, ErrUnknown
	}
	return Key{Site: site, Person: person}, nil
}

// Registration is how a service knows us: what it gave when we registered there.
type Registration struct{ ID, Secret string }

// Account is a stored account, with its secrets.
type Account struct {
	Token  *oauth2.Token
	Scopes string
}

// Status is what a page may know about an account.
type Status struct {
	Site        Site
	Scopes      string
	ConnectedAt time.Time
}
