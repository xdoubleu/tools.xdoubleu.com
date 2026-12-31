package http_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/service"
)

const (
	publishAt = "POST slack.com/api/views.publish"
	memberAt  = "GET slack.com/api/users.info"
	usersAt   = "GET pocket-id/api/admin/users"

	opened = `{"type":"event_callback","event":{
		"type":"app_home_opened","user":"U1","tab":"home"}}`
	fullMember = `{"team_id":"T1","is_email_confirmed":true,
		"profile":{"email":"me@example.com"}}`
)

func signature(secret, at, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v0:" + at + ":" + body))
	return "v0=" + hex.EncodeToString(mac.Sum(nil))
}

func (w world) fromSlack(secret string, at time.Time, body string) (int, string) {
	mux := http.NewServeMux()
	w.app.Routes("connections", router(mux, service.Visitor{}))
	r := httptest.NewRequest(http.MethodPost, "/slack/events", strings.NewReader(body))
	stamp := strconv.FormatInt(at.Unix(), 10)
	r.Header.Set("X-Slack-Request-Timestamp", stamp)
	r.Header.Set("X-Slack-Signature", signature(secret, stamp, body))
	return serve(mux, r)
}

// slackSays delivers body, signed, and waits until everything was done with it.
func (w world) slackSays(body string) {
	w.t.Helper()
	status, _ := w.fromSlack("slack-secret", time.Now(), body)
	require.Equal(w.t, ok, status)
	require.Eventually(w.t, func() bool {
		return w.app.Background.Shutdown(context.Background()) == nil
	}, time.Second, time.Millisecond)
}

func choice(channel string) string {
	return "payload=" + url.QueryEscape(fmt.Sprintf(`{
		"type":"block_actions","user":{"id":"U1"},"actions":[{
			"type":"static_select","action_id":"channel","block_id":"agents",
			"selected_option":{"value":%q}}]}`, channel))
}

// member has U1 in Slack, and p in Pocket ID with the same address.
func (w world) member(p person, user, group string) {
	w.answers("POST slack.com/api/auth.test", ok, `{"ok":true,"team_id":"T1"}`)
	w.answers(memberAt, ok, `{"ok":true,"user":`+user+`}`)
	w.answers(usersAt, ok, `{"data":[
		{"id":"not this one","email":"some-me@example.com"},
		{"id":"`+p.id+`","email":"Me@example.com"}]}`)
	w.withAddress(p, true, group)
	w.answers(listAt, ok, invited)
	w.answers(postAt, ok, arrived)
	w.answers(publishAt, ok, `{"ok":true}`)
}

func (w world) lastPage() string {
	w.t.Helper()
	shown := w.asked(publishAt)
	require.NotEmpty(w.t, shown)
	return shown[len(shown)-1].Sent
}

func TestAnAdminChoosesAChannelInSlack(t *testing.T) {
	w := newWorld(t)
	admin := someone("factory_admin")
	w.member(admin, fullMember, "factory_admin")

	w.slackSays(opened)
	page := w.lastPage()
	assert.Contains(t, page, `"user_id":"U1"`)
	assert.Contains(t, page, `"value":"C1"`)
	assert.NotContains(t, page, "initial_option")

	w.slackSays(choice("C1"))
	assert.Equal(t, "C1", w.slackPage(admin).Topics[0].Channel)
	page = w.lastPage()
	assert.Contains(t, page, "Saved.")
	assert.Contains(t, page, "initial_option")

	w.answers(postAt, ok, `{"ok":false,"error":"not_in_channel"}`)
	w.slackSays(choice("C2"))
	assert.Contains(t, w.lastPage(), "Nothing changed")
	assert.Equal(t, "C1", w.slackPage(admin).Topics[0].Channel)

	w.answers(listAt, ok, `{"ok":true,"channels":[]}`)
	w.slackSays(opened)
	assert.Contains(t, w.lastPage(), "Invite this app")
}

func TestInSlackOnlyAnAdminOfPocketIDSeesAndChoosesChannels(t *testing.T) {
	for name, tt := range map[string]struct{ user, group string }{
		"no admin": {fullMember, "alerts"},
		"another workspace": {
			strings.Replace(fullMember, "T1", "T2", 1), "factory_admin",
		},
		"not confirmed": {
			strings.Replace(fullMember, "true", "false", 1), "factory_admin",
		},
		"a guest": {
			strings.Replace(fullMember, "{", `{"is_restricted":true,`, 1),
			"factory_admin",
		},
		"gone": {
			strings.Replace(fullMember, "{", `{"deleted":true,`, 1),
			"factory_admin",
		},
	} {
		w := newWorld(t)
		p := someone("")
		w.member(p, tt.user, tt.group)
		w.slackSays(choice("C1"))
		assert.Contains(t, w.lastPage(), "Only Connections admins", name)
		assert.NotContains(t, w.lastPage(), "C1", name)
		assert.Empty(t, w.asked(postAt), name)
	}
}

func TestInSlackNoClearAnswerIsNo(t *testing.T) {
	for _, at := range []string{memberAt, usersAt} {
		w := newWorld(t)
		w.member(someone(""), fullMember, "factory_admin")
		w.answers(at, http.StatusForbidden, `{"ok":false,"error":"missing_scope"}`)
		w.slackSays(choice("C1"))
		assert.Contains(t, w.lastPage(), "Only Connections admins", at)
		assert.Empty(t, w.asked(postAt), at)
	}
	w := newWorld(t)
	p := someone("")
	w.member(p, fullMember, "factory_admin")
	w.withAddress(p, false, "factory_admin")
	w.slackSays(opened)
	assert.Contains(t, w.lastPage(), "Only Connections admins",
		"not verified in Pocket ID")
	w.answers(usersAt, ok, `{"data":[]}`)
	w.slackSays(opened)
	assert.Contains(t, w.lastPage(), "Only Connections admins", "unknown in Pocket ID")
}

func TestOnlyWhatSlackSignedNowCounts(t *testing.T) {
	w := newWorld(t)
	check := `{"type":"url_verification","challenge":"abc"}`
	status, body := w.fromSlack("slack-secret", time.Now(), check)
	assert.Equal(t, ok, status)
	assert.Equal(t, "abc", body)

	for name, tt := range map[string]struct {
		secret string
		at     time.Time
	}{
		"another secret": {"guess", time.Now()},
		"no secret":      {"", time.Now()},
		"repeated later": {"slack-secret", time.Now().Add(-6 * time.Minute)},
		"from later on":  {"slack-secret", time.Now().Add(6 * time.Minute)},
	} {
		status, body = w.fromSlack(tt.secret, tt.at, check)
		assert.Equal(t, unknown, status, name)
		assert.NotContains(t, body, "abc", name)
	}
	for _, broken := range []string{"{", "payload=%7B", "payload=%"} {
		status, _ = w.fromSlack("slack-secret", time.Now(), broken)
		assert.Equal(t, http.StatusBadRequest, status, broken)
	}
	// Other events, and lists of something else, change nothing.
	for _, other := range []string{
		`{"type":"event_callback","event":{"type":"message"}}`,
		"payload=" + url.QueryEscape(`{"type":"block_actions","actions":[{}]}`),
	} {
		w.slackSays(other)
	}
	assert.Empty(t, w.internet.Asked)
}

func TestWithoutItsSecretNothingFromSlackCounts(t *testing.T) {
	status, _ := newWorld(t, "SLACK_SIGNING_SECRET").fromSlack("", time.Now(), opened)
	assert.Equal(t, unknown, status)
	status, _ = newWorld(t, "SLACK_BOT_TOKEN").
		fromSlack("slack-secret", time.Now(), opened)
	assert.NotEqual(t, ok, status)
}
