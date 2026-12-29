package gateway_test

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

const (
	familyURL      = "http://family.localhost"
	connectionsURL = "http://connections.localhost"
	booksURL       = "http://books.localhost"
	foodURL        = "http://food.localhost"
)

// startEcho stands in for an app: it answers with what the gateway sent it.
func startEcho(t *testing.T) string {
	t.Helper()
	// The gateway's container has to reach it.
	listener, err := net.Listen("tcp", ":0")
	require.NoError(t, err)
	web := httptest.NewUnstartedServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			r.Header.Set("X-Echo-Path", r.URL.Path)
			_ = json.NewEncoder(w).Encode(r.Header)
		}))
	web.Listener.Close()
	web.Listener = listener
	web.Start()
	t.Cleanup(web.Close)
	_, port, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	return port
}

// addApp gives an app an entry in Pocket ID, for everyone or only some groups, and
// returns its secret.
func (s *stack) addApp(t *testing.T, app string, groups ...string) string {
	t.Helper()
	s.admin(t, http.MethodPost, "clients", object{
		"id": app, "name": app, "isPublic": false, "pkceEnabled": true,
		"skipConsent": true, "isGroupRestricted": len(groups) > 0,
		"callbackURLs": []string{"http://" + app + ".localhost/oauth/callback"},
	})
	for _, group := range groups {
		s.admin(t, http.MethodPut, "user-groups/"+group+"/allowed-clients",
			object{"clientIds": []string{app}})
	}
	secret, ok := s.admin(
		t, http.MethodPost, "clients/"+app+"/secrets", object{},
	)["secret"].(string)
	require.True(t, ok)
	return secret
}

// told is what the app hears about the visitor who opens address.
func (b *browser) told(t *testing.T, address string) http.Header {
	t.Helper()
	got := b.get(t, address)
	if got.status != http.StatusOK || got.url != address {
		return nil
	}
	var header http.Header
	require.NoError(t, json.Unmarshal([]byte(got.body), &header))
	return header
}

func (s *stack) testFamily(t *testing.T) {
	page := familyURL + "/"
	fake := http.Header{
		"X-User-Id": {s.owner}, "X-User-Groups": {"food"},
		"X-User-Email": {"owner@example.com"},
	}
	watcher := s.signedIn(t, s.watcher)
	watcher.header = fake
	told := watcher.told(t, page)
	require.NotNil(t, told)
	assert.Equal(t, []string{s.watcher}, told["X-User-Id"])
	assert.Equal(t, []string{"movies"}, told["X-User-Groups"])
	assert.Equal(t, []string{"watcher@example.com"}, told["X-User-Email"])

	assert.True(t, s.visitor(t, fake).get(t, page).asksToSignIn())
	health := s.visitor(t, fake).told(t, familyURL+"/healthz")
	require.NotNil(t, health)
	assert.Empty(t, health["X-User-Id"])
	assert.Empty(t, health["X-User-Email"])
	assert.Nil(t, s.signedIn(t, s.outsider).told(t, page))

	// An invite would be for whoever really has the address.
	s.admin(t, http.MethodPut, "users/"+s.watcher, object{
		"username": "watcher", "firstName": "watcher", "displayName": "watcher",
		"email": "owner-too@example.com", "emailVerified": false,
	})
	require.Eventually(t, func() bool {
		now := watcher.told(t, page)
		return now != nil && now.Get("X-User-Email") == ""
	}, soon, every)

	s.admin(t, http.MethodPut, "user-groups/"+s.movies+"/users",
		object{"userIds": []string{s.owner}})
	require.Eventually(t, func() bool {
		return watcher.get(t, page).status == http.StatusForbidden
	}, soon, every)
}

func (s *stack) testConnections(t *testing.T) {
	page := connectionsURL + "/"
	told := s.signedIn(t, s.manager).told(t, page)
	require.NotNil(t, told)
	assert.Equal(t, []string{"factory_admin"}, told["X-User-Groups"])
	assert.Empty(t, told["X-User-Email"])
	assert.Equal(t, http.StatusForbidden,
		s.signedIn(t, s.outsider).get(t, page).status)
}

// calendarKey signs person in to the calendar client and returns its access token.
func (s *stack) calendarKey(t *testing.T, person string) string {
	t.Helper()
	b := s.visitor(t, nil)
	s.signIn(t, b, person)
	b.client.CheckRedirect = func(r *http.Request, _ []*http.Request) error {
		if r.URL.Host != pocketIDHost || r.URL.Path == "/interaction" {
			return http.ErrUseLastResponse
		}
		return nil
	}
	verifier := oauth2.GenerateVerifier()
	redirect := foodURL + "/calendar/callback"
	query := url.Values{
		"client_id": {"calendar"}, "response_type": {"code"}, "state": {random(t)},
		"redirect_uri": {redirect}, "code_challenge_method": {"S256"},
		"code_challenge": {oauth2.S256ChallengeFromVerifier(verifier)},
		"scope":          {"openid groups"},
	}
	loc := b.location(t, pocketIDURL+"/authorize?"+query.Encode())
	if loc.Host == pocketIDHost && loc.Path == "/interaction" {
		id := loc.Query().Get("interaction")
		require.NotEmpty(t, id, loc)
		next, ok := s.ask(t, b.client, http.MethodPost,
			"oidc/interactions/"+id+"/complete",
			object{"step": "consent", "scopes": []string{"openid", "groups"}},
		)["redirectUrl"].(string)
		require.True(t, ok)
		if strings.HasPrefix(next, "/") {
			next = pocketIDURL + next
		}
		loc = b.location(t, next)
	}
	code := loc.Query().Get("code")
	require.NotEmpty(t, code, loc)
	answer := b.post(t, pocketIDURL+"/api/oidc/token", url.Values{
		"grant_type": {"authorization_code"}, "client_id": {"calendar"}, "code": {code},
		"redirect_uri": {redirect}, "code_verifier": {verifier},
	})
	var token struct {
		Access string `json:"access_token"`
	}
	require.NoError(t, json.Unmarshal([]byte(answer.body), &token))
	require.NotEmpty(t, token.Access, answer.body)
	return token.Access
}

// A calendar key is a person's Pocket ID token: the gateway checks it, passes
// who the person is and strips the key from the address.
func (s *stack) testFoodCalendar(t *testing.T) {
	key := s.calendarKey(t, s.owner)
	guest := s.visitor(t, nil)
	plan := "4001e9cf-3fbe-4b09-863f-bd1654cfbf76.ics"
	told := guest.told(t, foodURL+"/mealplans/ical/"+key+"/"+plan)
	require.NotNil(t, told)
	assert.Equal(t, []string{s.owner}, told["X-User-Id"])
	require.Len(t, told["X-User-Groups"], 1)
	assert.Contains(t, told["X-User-Groups"][0], "food")
	assert.Equal(t, []string{"/mealplans/ical/" + plan}, told["X-Echo-Path"])
	bad := s.visitor(t, nil).get(t, foodURL+"/mealplans/ical/not-a-key/plan.ics")
	assert.NotEqual(t, http.StatusOK, bad.status)
	// Leaving the group stops the key within seconds.
	s.admin(t, http.MethodPut, "user-groups/"+s.food+"/users",
		object{"userIds": []string{s.stranger}})
	page := foodURL + "/mealplans/ical/" + key + "/plan.ics"
	require.Eventually(t, func() bool {
		return guest.get(t, page).status != http.StatusOK
	}, soon, every)
	// Put the owner back for the tests after this one.
	s.admin(t, http.MethodPut, "user-groups/"+s.food+"/users",
		object{"userIds": []string{s.owner, s.stranger}})
}

// Books checks the secret in the address. It refuses a Kobo that doesn't come over
// https, so what the tunnel says of that has to arrive.
func (s *stack) testKobo(t *testing.T) {
	kobo := s.visitor(t, http.Header{
		"X-User-Id": {s.owner}, "X-User-Groups": {"books"},
		"X-Forwarded-Proto": {"https"}, "X-Kobo-Synctoken": {"x"},
	})
	told := kobo.told(t, booksURL+"/books/kobo/secret/v1/library/sync")
	require.NotNil(t, told)
	assert.Empty(t, told["X-User-Id"])
	assert.Empty(t, told["X-User-Groups"])
	assert.Equal(t, []string{"https"}, told["X-Forwarded-Proto"])
	assert.Equal(t, []string{"x"}, told["X-Kobo-Synctoken"])

	for _, path := range []string{"/", "/books/library", "/books/kobos", "/settings"} {
		assert.True(t, kobo.get(t, booksURL+path).asksToSignIn(), path)
	}
}
