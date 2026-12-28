package http

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"tools.xdoubleu.com/apps/connections/api/internal/services"
	"tools.xdoubleu.com/kit/api/threading"
)

const (
	// maxAge is how old a request may be, so that nobody can repeat one later.
	maxAge = 5 * time.Minute
	// maxEvent is far more than Slack sends.
	maxEvent = 1 << 20
	// changeWithin is for all the questions after Slack got its answer.
	changeWithin = 30 * time.Second
)

// SlackEvents takes what Slack sends when someone opens the app's page there or
// chooses a channel. It is open to everyone, so only Slack's signature counts.
type SlackEvents struct {
	secret     string
	home       *services.SlackHome
	background *threading.Background
}

// NewSlackEvents returns the handler. Without a secret it refuses everything.
func NewSlackEvents(
	secret string, home *services.SlackHome, background *threading.Background,
) *SlackEvents {
	return &SlackEvents{secret: secret, home: home, background: background}
}

// event is both an event and, for the check when the address is entered, a
// question to send challenge back.
type event struct {
	Type      string `json:"type"`
	Challenge string `json:"challenge"`
	Event     struct {
		Type string `json:"type"`
		User string `json:"user"`
		Tab  string `json:"tab"`
	} `json:"event"`
}

type interaction struct {
	Type string `json:"type"`
	User struct {
		ID string `json:"id"`
	} `json:"user"`
	Actions []struct {
		Action string `json:"action_id"`
		Topic  string `json:"block_id"`
		Option struct {
			Value string `json:"value"`
		} `json:"selected_option"`
	} `json:"actions"`
}

// ServeHTTP answers at once, as Slack waits no longer than three seconds. The
// work comes after that.
func (s *SlackEvents) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEvent))
	if err != nil || !s.fromSlack(r.Header, body, time.Now()) {
		http.Error(w, "only for Slack", http.StatusUnauthorized)
		return
	}
	if form, isForm := strings.CutPrefix(string(body), "payload="); isForm {
		s.interaction(w, r, form)
		return
	}
	var sent event
	if err = json.Unmarshal(body, &sent); err != nil {
		http.Error(w, "not an event", http.StatusBadRequest)
		return
	}
	if sent.Type == "url_verification" {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, sent.Challenge)
		return
	}
	if sent.Event.Type == "app_home_opened" && sent.Event.Tab == "home" {
		s.later(r.Context(), func(ctx context.Context) {
			s.home.Opened(ctx, sent.Event.User)
		})
	}
}

func (s *SlackEvents) interaction(
	w http.ResponseWriter, r *http.Request, form string,
) {
	var sent interaction
	raw, err := url.QueryUnescape(form)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &sent)
	}
	if err != nil {
		http.Error(w, "not an interaction", http.StatusBadRequest)
		return
	}
	for _, action := range sent.Actions {
		if sent.Type == "block_actions" && action.Action == services.ChooseChannel &&
			action.Option.Value != "" {
			s.later(r.Context(), func(ctx context.Context) {
				s.home.Chosen(ctx, sent.User.ID, action.Topic, action.Option.Value)
			})
		}
	}
}

func (s *SlackEvents) later(ctx context.Context, work func(context.Context)) {
	s.background.Go(ctx, "slack home", func(ctx context.Context) {
		ctx, cancel := context.WithTimeout(ctx, changeWithin)
		defer cancel()
		work(ctx)
	})
}

// fromSlack checks Slack's signature: over the time and the body, with a secret
// that only Slack and we have.
func (s *SlackEvents) fromSlack(header http.Header, body []byte, now time.Time) bool {
	at := header.Get("X-Slack-Request-Timestamp")
	seconds, err := strconv.ParseInt(at, 10, 64)
	if err != nil || s.secret == "" ||
		now.Sub(time.Unix(seconds, 0)).Abs() > maxAge {
		return false
	}
	mac := hmac.New(sha256.New, []byte(s.secret))
	mac.Write([]byte("v0:" + at + ":"))
	mac.Write(body)
	want := "v0=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(want), []byte(header.Get("X-Slack-Signature")))
}
