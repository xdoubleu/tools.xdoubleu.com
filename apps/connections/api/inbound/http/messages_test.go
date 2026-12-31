package http_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/mailer"
)

const conflict = http.StatusConflict

// tell has app ask for something to be sent.
func (w world) tell(app asker, path, body string) (int, string) {
	mux := http.NewServeMux()
	w.app.RoutesForApps(router(mux, app))
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return serve(mux, r)
}

// withAddress puts p in Pocket ID with the address me@example.com.
func (w world) withAddress(p person, verified bool, group string) {
	body, err := json.Marshal(map[string]any{
		"id": p.id, "email": "me@example.com", "emailVerified": verified,
		"userGroups": []map[string]string{{"name": group}},
	})
	require.NoError(w.t, err)
	w.answers("GET pocket-id/api/admin/users/"+p.id, ok, string(body))
}

func TestMailGoesOnlyToSomeoneWithTheApp(t *testing.T) {
	var got []string
	status := ok
	resend := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			got = append(got, string(body))
			w.WriteHeader(status)
		}))
	t.Cleanup(resend.Close)
	mailer.SetBaseURL(resend.URL)
	t.Cleanup(func() { mailer.SetBaseURL("https://api.resend.com") })

	w := newWorld(t)
	me := someone("feeds")
	mail := func() int {
		got, _ := w.tell("feeds", "/people/"+me.id+"/mail", `{"subject":"s","text":"x"}`)
		return got
	}
	w.withAddress(me, true, "feeds")
	assert.Equal(t, noContent, mail())
	require.Len(t, got, 1)
	assert.JSONEq(t, `{
		"from":"apps@example.com","to":["me@example.com"],"subject":"s","text":"x"
	}`, got[0])

	w.withAddress(me, true, "books")
	assert.Equal(t, notFound, mail(), "left the group")
	w.withAddress(me, false, "feeds")
	assert.Equal(t, notFound, mail(), "not verified")
	w.answers("GET pocket-id/api/admin/users/"+me.id, http.StatusBadGateway, "")
	assert.Equal(t, outOfOrder, mail(), "no clear answer")
	assert.Len(t, got, 1)

	w.withAddress(me, true, "feeds")
	status = http.StatusBadGateway
	assert.Equal(t, outOfOrder, mail())
}

func TestMailByAddressGoesToAVerifiedPerson(t *testing.T) {
	var got []string
	status := ok
	resend := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			got = append(got, string(body))
			w.WriteHeader(status)
		}))
	t.Cleanup(resend.Close)
	mailer.SetBaseURL(resend.URL)
	t.Cleanup(func() { mailer.SetBaseURL("https://api.resend.com") })

	w := newWorld(t)
	me := someone("food")
	body, err := json.Marshal(map[string]any{
		"id": me.id, "email": "me@example.com", "emailVerified": true,
		"userGroups": []map[string]string{{"name": "food"}},
	})
	require.NoError(t, err)
	w.answers("GET pocket-id/api/admin/users", ok,
		`{"data":[{"id":"`+me.id+`","email":"me@example.com"}]}`)
	w.answers("GET pocket-id/api/admin/users/"+me.id, ok, string(body))
	invite := `{"email":"me@example.com","subject":"s","text":"x"}`

	code, _ := w.tell("family", "/mail", invite)
	assert.Equal(t, noContent, code)
	require.Len(t, got, 1)
	assert.JSONEq(t, `{
		"from":"apps@example.com","to":["me@example.com"],"subject":"s","text":"x"
	}`, got[0])

	// Apps that may not send mail can't use it either.
	status, _ = w.tell("games", "/mail", invite)
	assert.Equal(t, refused, status)
	status, _ = w.tell("", "/mail", invite)
	assert.Equal(t, refused, status)

	// Unknown or unverified addresses get no mail.
	w.answers("GET pocket-id/api/admin/users", ok, `{"data":[]}`)
	status, _ = w.tell("family", "/mail", invite)
	assert.Equal(t, notFound, status)
}

func TestWithoutMail(t *testing.T) {
	w := newWorld(t, "RESEND_API_KEY")
	me := someone("feeds")
	w.withAddress(me, true, "feeds")
	status, _ := w.tell("feeds", "/people/"+me.id+"/mail", `{"subject":"s","text":"x"}`)
	assert.Equal(t, conflict, status)
	assert.Empty(t, w.internet.Asked)
}

func TestMessagesAreGone(t *testing.T) {
	w := newWorld(t)
	status, _ := w.tell("factory", "/messages/agents", `{"text":"x"}`)
	assert.Equal(t, notFound, status)
	assert.Empty(t, w.internet.Asked)
}
