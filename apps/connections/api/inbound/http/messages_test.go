package http_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	connectionshttp "tools.xdoubleu.com/apps/connections/api/inbound/http"
	"tools.xdoubleu.com/apps/connections/api/internal/connectionstest"
	"tools.xdoubleu.com/kit/api/httpclient"
	"tools.xdoubleu.com/platform/api/mailer"
)

const (
	conflict = http.StatusConflict

	postAt = "POST slack.com/api/chat.postMessage"
	listAt = "GET slack.com/api/users.conversations"

	invited = `{"ok":true,"channels":[{"id":"C2","name":"noise"},
		{"id":"C1","name":"agents"}]}`
	arrived = `{"ok":true,"channel":"C1","ts":"17.1"}`

	toAgents = "/messages/agents"
)

// tell has app ask for something to be sent.
func (w world) tell(app asker, path, body string) (int, string) {
	mux := http.NewServeMux()
	w.app.RoutesForApps(router(mux, app))
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return serve(mux, r)
}

func (w world) chooses(p person, topic, channel string) int {
	status, _ := w.send(p, http.MethodPut, "/slack/"+topic, `{"channel":"`+channel+`"}`)
	return status
}

func (w world) slackPage(p person) connectionshttp.Slack {
	w.t.Helper()
	status, body := w.send(p, http.MethodGet, "/slack", "")
	require.Equal(w.t, ok, status, body)
	var page connectionshttp.Slack
	require.NoError(w.t, json.Unmarshal([]byte(body), &page))
	return page
}

func TestAMessageGoesToTheChosenChannel(t *testing.T) {
	w := newWorld(t)
	admin := someone("connections_admin")
	w.answers(listAt, ok, invited)
	w.answers(postAt, ok, arrived)
	hello := `{"text":"hello"}`

	status, _ := w.tell("factory", toAgents, hello)
	assert.Equal(t, conflict, status, "nothing chosen yet")
	assert.Empty(t, w.asked(postAt))

	require.Equal(t, noContent, w.chooses(admin, "agents", "C1"))
	page := w.slackPage(admin)
	assert.True(t, page.SetUp)
	assert.Equal(t, []connectionshttp.Topic{
		{Topic: "agents", Channel: "C1"}, {Topic: "apps", Channel: ""},
	}, page.Topics)
	assert.Equal(t, []connectionshttp.Channel{
		{ID: "C1", Name: "agents"}, {ID: "C2", Name: "noise"},
	}, page.Channels)

	status, body := w.tell("factory", toAgents, hello)
	assert.Equal(t, ok, status)
	assert.Contains(t, body, `"C1:17.1"`)
	posts := w.asked(postAt)
	require.Len(t, posts, 2, "the test message, and this one")
	assert.JSONEq(t, `{"channel":"C1","text":"hello"}`, posts[1].Sent)
	assert.Equal(t, "Bearer slack-token", posts[1].Header.Get("Authorization"))
}

func TestAnAnswerStaysInItsThreadAndItsChannel(t *testing.T) {
	w := newWorld(t)
	admin := someone("connections_admin")
	w.answers(postAt, ok, arrived)
	require.Equal(t, noContent, w.chooses(admin, "agents", "C1"))
	for thread, want := range map[string]string{
		"C1:16.5": `{"channel":"C1","text":"x","thread_ts":"16.5"}`,
		// The channel changed meanwhile, or the app made one up.
		"C9:16.5": `{"channel":"C1","text":"x"}`,
		"C9":      `{"channel":"C1","text":"x"}`,
	} {
		status, _ := w.tell("factory", toAgents, `{"text":"x","thread":"`+thread+`"}`)
		require.Equal(t, ok, status)
		posts := w.asked(postAt)
		assert.JSONEq(t, want, posts[len(posts)-1].Sent, thread)
	}
}

func TestAnAppSendsOnlyWhatIsListed(t *testing.T) {
	w := newWorld(t)
	me := someone("games,feeds,factory")
	w.inPocketID(me, false, "games", "feeds", "factory")
	mail := "/people/" + me.id + "/mail"
	for _, tt := range []struct {
		app        asker
		path, body string
		want       int
	}{
		{"games", toAgents, `{"text":"x"}`, refused},
		{"factory", "/messages/apps", `{"text":"x"}`, refused},
		{"factory", "/messages/mail", `{"text":"x"}`, notFound},
		{"factory", "/messages/urgent", `{"text":"x"}`, notFound},
		{"factory", toAgents, `{"text":""}`, invalid},
		{"factory", mail, `{"subject":"s","text":"x"}`, refused},
		{"games", mail, `{"subject":"s","text":"x"}`, refused},
		{"", mail, `{"subject":"s","text":"x"}`, refused},
	} {
		status, _ := w.tell(tt.app, tt.path, tt.body)
		assert.Equal(t, tt.want, status, "%s %s", tt.app, tt.path)
	}
	assert.Empty(t, w.internet.Asked)
}

func TestOnlyAnAdminChoosesAChannelThatWorks(t *testing.T) {
	w := newWorld(t)
	admin := someone("connections_admin")
	user := someone("factory")
	assert.Equal(t, refused, w.chooses(user, "agents", "C1"))
	status, _ := w.send(user, http.MethodGet, "/slack", "")
	assert.Equal(t, refused, status)
	assert.Empty(t, w.internet.Asked)

	w.answers(postAt, ok, arrived)
	require.Equal(t, noContent, w.chooses(admin, "agents", "C1"))
	for _, why := range []string{"not_in_channel", "channel_not_found", "is_archived"} {
		w.answers(postAt, ok, `{"ok":false,"error":"`+why+`"}`)
		assert.Equal(t, conflict, w.chooses(admin, "agents", "C2"), why)
	}
	w.answers(postAt, ok, `{"ok":false,"error":"invalid_auth"}`)
	assert.Equal(t, outOfOrder, w.chooses(admin, "agents", "C2"))
	assert.Equal(t, notFound, w.chooses(admin, "urgent", "C2"))
	assert.Equal(t, invalid, w.chooses(admin, "agents", "D1"), "not a person")

	assert.Equal(t, "C1", w.slackPage(admin).Topics[0].Channel, "the old one stays")
}

func TestWhenSlackIsDown(t *testing.T) {
	httpclient.SetBackoffBase(time.Millisecond)
	t.Cleanup(func() { httpclient.SetBackoffBase(httpclient.DefaultBackoffBase) })
	w := newWorld(t)
	admin := someone("connections_admin")
	w.answers(postAt, ok, arrived)
	require.Equal(t, noContent, w.chooses(admin, "agents", "C1"))

	w.answers(postAt, http.StatusBadGateway, "<html>")
	w.answers(listAt, http.StatusBadGateway, "<html>")
	status, body := w.tell("factory", toAgents, `{"text":"x"}`)
	assert.Equal(t, outOfOrder, status)
	assert.NotContains(t, body, "slack")
	assert.Len(t, w.asked(postAt), 4, "the choice, and three tries")
	page := w.slackPage(admin)
	assert.True(t, page.SetUp)
	assert.Empty(t, page.Channels)
	assert.Equal(t, "C1", page.Topics[0].Channel)
}

func TestWithoutASlackAppOrMail(t *testing.T) {
	w := newWorld(t, "SLACK_BOT_TOKEN", "RESEND_API_KEY")
	admin := someone("connections_admin")
	assert.False(t, w.slackPage(admin).SetUp)
	assert.Equal(t, conflict, w.chooses(admin, "agents", "C1"))
	status, _ := w.tell("factory", toAgents, `{"text":"x"}`)
	assert.Equal(t, conflict, status)
	me := someone("feeds")
	w.withAddress(me, true, "feeds")
	status, _ = w.tell("feeds", "/people/"+me.id+"/mail", `{"subject":"s","text":"x"}`)
	assert.Equal(t, conflict, status)
}

func TestAllChannelsAreListed(t *testing.T) {
	w := newWorld(t)
	w.internet.Answers[listAt] = func(r connectionstest.Request) (int, string) {
		if r.URL.Query().Get("cursor") == "next" {
			return ok, `{"ok":true,"channels":[{"id":"G3","name":"a-private-one"}]}`
		}
		return ok, `{"ok":true,"channels":[{"id":"C1","name":"b"}],
			"response_metadata":{"next_cursor":"next"}}`
	}
	assert.Equal(t, []connectionshttp.Channel{
		{ID: "G3", Name: "a-private-one"}, {ID: "C1", Name: "b"},
	}, w.slackPage(someone("connections_admin")).Channels)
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
