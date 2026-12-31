package gateway_test

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	familyURL      = "https://family.xdoubleu.com"
	connectionsURL = "https://connections.xdoubleu.com"
	booksURL       = "https://books.xdoubleu.com"
	foodURL        = "https://food.xdoubleu.com"
	idURL          = "https://id.xdoubleu.com"
	aiURL          = "https://ai.xdoubleu.com"
	toolsURL       = "https://tools.xdoubleu.com"
)

// startEcho stands in for an app: it answers with what the gateway sent it.
func startEcho(t *testing.T) string {
	t.Helper()
	// The gateway's container has to reach it.
	listener, err := net.Listen("tcp", ":0")
	require.NoError(t, err)
	web := httptest.NewUnstartedServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/upload":
				n, copyErr := io.Copy(io.Discard, r.Body)
				if copyErr != nil {
					http.Error(w, copyErr.Error(), http.StatusBadRequest)
					return
				}
				r.Header.Set("X-Echo-Body-Length", strconv.FormatInt(n, 10))
				_ = json.NewEncoder(w).Encode(r.Header)
				return
			case "/stream":
				flusher, _ := w.(http.Flusher)
				_, _ = io.WriteString(w, "one\n")
				flusher.Flush()
				time.Sleep(time.Second)
				_, _ = io.WriteString(w, "two\n")
				return
			case "/redirect":
				http.Redirect(w, r, "/landing?from=old", http.StatusFound)
				return
			}
			r.Header.Set("X-Echo-Path", r.URL.Path)
			r.Header.Set("X-Echo-Host", r.Host)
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
		"callbackURLs": []string{"https://" + app + ".xdoubleu.com/oauth/callback"},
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

// calendarKey signs person in to a program and returns its access token.
func (s *stack) calendarKey(t *testing.T, person string) string {
	t.Helper()
	return s.allow(t, person, "", "openid groups")
}

// A calendar key is a person's Pocket ID token: the gateway checks it, passes
// who the person is and strips the key from the address.
func (s *stack) testFoodCalendar(t *testing.T) {
	// The programs test takes everyone out of this group.
	s.admin(t, http.MethodPut, "user-groups/"+s.food+"/users",
		object{"userIds": []string{s.owner, s.stranger}})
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

// A Kobo key is a person's Pocket ID token: the gateway checks it, passes who
// the person is and keeps the key in the address for Books' answers.
func (s *stack) testKobo(t *testing.T) {
	s.admin(t, http.MethodPut, "user-groups/"+s.books+"/users",
		object{"userIds": []string{s.owner}})
	key := s.calendarKey(t, s.owner)
	kobo := s.visitor(t, http.Header{
		"X-Forwarded-Proto": {"https"}, "X-Kobo-Synctoken": {"x"},
	})
	path := "/books/kobo/" + key + "/v1/library/sync"
	told := kobo.told(t, booksURL+path)
	require.NotNil(t, told)
	assert.Equal(t, []string{s.owner}, told["X-User-Id"])
	require.Len(t, told["X-User-Groups"], 1)
	assert.Contains(t, told["X-User-Groups"][0], "books")
	assert.Equal(t, []string{path}, told["X-Echo-Path"])
	assert.Equal(t, []string{"https"}, told["X-Forwarded-Proto"])
	assert.Equal(t, []string{"x"}, told["X-Kobo-Synctoken"])
	bad := s.visitor(t, nil).get(t, booksURL+"/books/kobo/not-a-key/v1/library/sync")
	assert.NotEqual(t, http.StatusOK, bad.status)
	// Leaving the group stops the key within seconds.
	s.admin(t, http.MethodPut, "user-groups/"+s.books+"/users",
		object{"userIds": []string{s.stranger}})
	require.Eventually(t, func() bool {
		return kobo.get(t, booksURL+path).status != http.StatusOK
	}, soon, every)
	s.admin(t, http.MethodPut, "user-groups/"+s.books+"/users",
		object{"userIds": []string{}})
	for _, page := range []string{"/", "/books/library", "/books/kobos", "/settings"} {
		assert.True(t, kobo.get(t, booksURL+page).asksToSignIn(), page)
	}
	s.testKoboGateway(t)
}

// A Kobo Gateway key is a person's Pocket ID token sent as a bearer token: the
// gateway checks it, passes who the person is, and strips it before Books.
func (s *stack) testKoboGateway(t *testing.T) {
	s.admin(t, http.MethodPut, "user-groups/"+s.books+"/users",
		object{"userIds": []string{s.owner}})
	key := s.calendarKey(t, s.owner)
	helper := s.visitor(t, http.Header{"Authorization": {"Bearer " + key}})
	path := "/downloads/kobo-gateway/appcast.xml"
	told := helper.told(t, booksURL+path)
	require.NotNil(t, told)
	assert.Equal(t, []string{s.owner}, told["X-User-Id"])
	require.Len(t, told["X-User-Groups"], 1)
	assert.Contains(t, told["X-User-Groups"][0], "books")
	assert.Equal(t, []string{path}, told["X-Echo-Path"])
	assert.Empty(t, told["Authorization"])
	bad := s.visitor(t, nil).get(t, booksURL+path)
	assert.NotEqual(t, http.StatusOK, bad.status)
	// Leaving the group stops the key within seconds.
	s.admin(t, http.MethodPut, "user-groups/"+s.books+"/users",
		object{"userIds": []string{s.stranger}})
	require.Eventually(t, func() bool {
		return helper.get(t, booksURL+path).status != http.StatusOK
	}, soon, every)
	s.admin(t, http.MethodPut, "user-groups/"+s.books+"/users",
		object{"userIds": []string{}})
}
