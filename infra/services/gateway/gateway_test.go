// Package gateway_test runs the real gateway, Pocket ID and Polls in containers
// and checks who gets in. CI runs it before any of them is updated.
package gateway_test

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	list = pollsURL + "/"
	// The gateway asks Pocket ID again every 5 seconds.
	soon  = 15 * time.Second
	every = 500 * time.Millisecond
)

func random(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 32)
	_, err := rand.Read(raw)
	require.NoError(t, err)
	return hex.EncodeToString(raw)
}

//nolint:funlen // one end-to-end walk through the gateway
func TestGateway(t *testing.T) {
	if os.Getenv("GATEWAY_TEST") == "" {
		t.Skip("needs Docker: GATEWAY_TEST=1")
	}
	s := startStack(t)
	owner := s.signedIn(t, s.owner)
	poll := owner.create(t)
	link := owner.shareLink(t, poll)

	// The order matters: later ones take access away.
	t.Run("programs", s.testPrograms)
	t.Run("only people in the group", func(t *testing.T) {
		assert.False(t, s.signedIn(t, s.outsider).get(t, list).inside())
		visitor := s.visitor(t, nil)
		assert.True(t, visitor.get(t, list).asksToSignIn())
		visitor.asksEverywhere(t)
	})
	t.Run("a disabled person is refused", func(t *testing.T) {
		created := s.admin(t, http.MethodPost, "users", object{
			"username": "disabled", "firstName": "disabled", "displayName": "disabled",
			"email": "disabled@example.com", "emailVerified": true,
			"userGroupIds": []string{s.group},
		})
		disabled, ok := created["id"].(string)
		require.True(t, ok)
		person := s.signedIn(t, disabled)
		require.True(t, person.get(t, list).inside())
		s.admin(t, http.MethodPut, "users/"+disabled, object{
			"username": "disabled", "firstName": "disabled", "displayName": "disabled",
			"email": "disabled@example.com", "emailVerified": true, "disabled": true,
		})
		require.Eventually(t, func() bool {
			return !person.get(t, list).inside()
		}, soon, every)
	})
	t.Run("nobody can say who they are", func(t *testing.T) {
		as := http.Header{
			"X-User-Id": {s.owner}, "X-User-Groups": {"polls"},
			"X-User-Session": {"x"}, "X-Session": {"live"},
		}
		assert.True(t, s.visitor(t, as).get(t, poll).asksToSignIn())
		member := s.signedIn(t, s.member)
		member.header = as
		assert.True(t, member.get(t, list).inside())
		assert.Equal(t, http.StatusNotFound, member.get(t, poll).status)
	})
	t.Run("the second step and the app need the key", func(t *testing.T) {
		for _, address := range []string{s.secondStep, s.app} {
			direct := s.visitor(t, http.Header{
				"X-User-Id": {s.owner}, "X-User-Groups": {"polls"},
				"X-Gateway-Key": {"another-app"},
			})
			direct.send = map[string]string{secondStepHost: address}
			assert.Equal(t, http.StatusForbidden, direct.get(t, pollsHTTPURL+"/").status)
		}
	})
	t.Run("the key of Polls opens no other app", s.testKeyPerApp)
	t.Run("a poll's link leads to Polls", func(t *testing.T) {
		assert.Contains(t, owner.get(t, poll).body,
			`value="`+strings.Replace(link, "http://", "https://", 1))
	})
	t.Run("a poll's link works without signing in", func(t *testing.T) {
		visitor := s.visitor(t, nil)
		assert.True(t, visitor.get(t, link).inside())
		old := strings.Replace(link, "/vote/", "/polls/vote/", 1)
		assert.Equal(t, link, visitor.get(t, old).url)
		assert.Equal(t, http.StatusOK, visitor.get(t, pollsURL+"/theme-init.js").status)
	})
	t.Run("the alerts can ask the app whether it works", func(t *testing.T) {
		health := s.visitor(t, nil).get(t, pollsURL+"/healthz")
		assert.Equal(t, pollsURL+"/healthz", health.url)
		assert.Equal(t, http.StatusOK, health.status)
	})
	t.Run("Pocket ID signs in without the gateway", s.testPocketIDPassThrough)
	t.Run("hostname routes ignore connection SNI", s.testHostnameRoutingIgnoresSNI)
	t.Run("Open WebUI passes uploads and streams", s.testOpenWebUIPassThrough)
	t.Run("the limit on votes is per visitor", func(t *testing.T) {
		busy := s.visitor(t, http.Header{"X-Forwarded-For": {"203.0.113.1"}})
		assert.Eventually(t, func() bool {
			return !busy.get(t, link).inside()
		}, soon, time.Millisecond)
		other := s.visitor(t, http.Header{"X-Forwarded-For": {"203.0.113.2"}})
		assert.True(t, other.get(t, link).inside())
	})
	t.Run("a form still arrives after the session's hour", func(t *testing.T) {
		owner.expire(t, s.sessionKey)
		owner.create(t)
	})
	t.Run("renewing a session works after Pocket ID forgets it", s.testRenewal)
	t.Run("signing out in the app", func(t *testing.T) {
		member := s.signedIn(t, s.member)
		require.True(t, member.get(t, list).inside())
		member.leavePocketID(t)
		member.post(t, pollsURL+"/sign-out", nil)
		assert.True(t, member.get(t, list).asksToSignIn())
	})
	t.Run("a deploy of the app doesn't interrupt it", func(t *testing.T) {
		require.True(t, owner.get(t, list).inside())
		s.deployPolls(t)
		assert.True(t, owner.get(t, list).inside())
	})
	t.Run("a restart of the proxy keeps it working", func(t *testing.T) {
		require.True(t, owner.get(t, list).inside())
		docker(t, "restart", "-t", "1", s.name("pocket-id-proxy"))
		s.proxy = s.port(t, "pocket-id-proxy", "8080")
		s.healthy(t, s.proxy)
		require.Eventually(t, func() bool {
			return owner.get(t, list).inside()
		}, soon, every)
	})
	t.Run("signing out of Pocket ID signs out here", func(t *testing.T) {
		s.admin(t, http.MethodDelete, "users/"+s.owner+"/sessions", nil)
		require.Eventually(t, func() bool {
			return owner.get(t, list).asksToSignIn()
		}, soon, every)
		s.signIn(t, owner, s.owner)
		assert.True(t, owner.get(t, poll).inside())
	})
	t.Run("leaving the group", func(t *testing.T) {
		s.admin(t, http.MethodPut, "user-groups/"+s.group+"/users",
			map[string]any{"userIds": []string{s.member}})
		require.Eventually(t, func() bool {
			return owner.get(t, list).status == http.StatusForbidden
		}, soon, every)
	})
	t.Run("Family is for who has an app that needs it", s.testFamily)
	t.Run("Connections is for its admins too", s.testConnections)
	t.Run("a Kobo syncs without signing in", s.testKobo)
	t.Run("a calendar key works for its person", s.testFoodCalendar)
	t.Run("without Pocket ID only the links work", func(t *testing.T) {
		s.testWithoutPocketID(t, link)
	})
}

func (s *stack) testRenewal(t *testing.T) {
	t.Helper()
	member := s.signedIn(t, s.member)
	require.True(t, member.get(t, list).inside())
	// offline_access keeps the refresh token valid after the Pocket ID session ends.
	sessionIDs := s.sessions(t, s.member)
	require.NotEmpty(t, sessionIDs)
	for _, id := range sessionIDs {
		s.admin(t, http.MethodDelete, "users/"+s.member+"/sessions/"+id, nil)
	}
	member.expire(t, s.sessionKey)
	got := member.notFollowing().get(t, list)
	assert.Equal(t, http.StatusSeeOther, got.status, got.location)
	assert.Equal(t, "/", got.location)
	assert.True(t, member.get(t, list).asksToSignIn())
}

func (s *stack) testKeyPerApp(t *testing.T) {
	for _, app := range []string{
		"trains", "todos", "family", "connections", "games", "movies", "food",
		"feeds", "books", "alerts", "learningpaths", "taste",
	} {
		as := http.Header{
			"X-User-Id": {s.owner}, "X-User-Groups": {app},
			"X-User-Session": {"x"}, "X-Gateway-Key": {s.pollsKey},
		}
		direct := s.visitor(t, as)
		direct.send = map[string]string{app + ".xdoubleu.com:80": s.secondStep}
		got := direct.get(t, "http://"+app+".xdoubleu.com/")
		assert.Equal(t, http.StatusForbidden, got.status, app)
	}
}

func (s *stack) testWithoutPocketID(t *testing.T, link string) {
	t.Helper()
	member := s.signedIn(t, s.member)
	require.True(t, member.get(t, list).inside())
	docker(t, "stop", "-t", "1", s.name("pocket-id"))
	require.Eventually(t, func() bool {
		return member.get(t, list).status >= http.StatusForbidden
	}, soon, every)
	assert.True(t, s.visitor(t, nil).get(t, link).inside())
}
