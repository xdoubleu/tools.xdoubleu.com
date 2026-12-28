// Package slackapp is our own Slack app. It may post (chat:write) and see which
// channels it was invited to (channels:read, groups:read), not post elsewhere.
package slackapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/kit/api/httpclient"
)

const (
	address  = "https://slack.com/api/"
	attempts = 3
	// pageSize and maxPages are far more than anyone invites it to.
	pageSize = "200"
	maxPages = 5
)

// App talks to Slack with the token of the app.
type App struct {
	token string
	http  *httpclient.Client
}

// New returns the app, which sends its requests through client.
func New(token string, client *http.Client, logger *slog.Logger) *App {
	return &App{
		token: token,
		http: httpclient.New(httpclient.Config{
			Name: "slack-app", Logger: logger, MaxAttempts: attempts,
			Timeout: client.Timeout, HTTPClient: client,
		}),
	}
}

// refusal is Slack's own word for what is wrong, such as invalid_auth.
type refusal string

func (r refusal) Error() string { return "slack refused: " + string(r) }

// ask sends a request and reads the answer into out. Slack also refuses with
// status 200.
func (a *App) ask(ctx context.Context, req *httpclient.Request, out any) error {
	res, err := a.http.Do(ctx, req.SetHeader("Authorization", "Bearer "+a.token))
	if err != nil {
		return err
	}
	var how struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err = json.Unmarshal(res.Body, &how); err != nil {
		return fmt.Errorf("slack answered %d: %w", res.StatusCode, err)
	}
	if !how.OK {
		return refusal(how.Error)
	}
	return json.Unmarshal(res.Body, out)
}

func (a *App) send(ctx context.Context, method string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return a.ask(ctx, httpclient.NewRequest(http.MethodPost, address+method).
		SetHeader("Content-Type", "application/json; charset=utf-8").SetBody(raw), out)
}

// Channels returns the channels it was invited to, by name.
func (a *App) Channels(ctx context.Context) ([]domain.Channel, error) {
	query := url.Values{
		"types": {"public_channel,private_channel"}, "exclude_archived": {"true"},
		"limit": {pageSize},
	}
	var found []domain.Channel
	for range maxPages {
		var page struct {
			Channels []domain.Channel `json:"channels"`
			More     struct {
				Cursor string `json:"next_cursor"`
			} `json:"response_metadata"`
		}
		err := a.ask(ctx, httpclient.NewRequest(
			http.MethodGet, address+"users.conversations?"+query.Encode(),
		), &page)
		if err != nil {
			return nil, err
		}
		found = append(found, page.Channels...)
		if page.More.Cursor == "" {
			break
		}
		query.Set("cursor", page.More.Cursor)
	}
	slices.SortFunc(found, func(a, b domain.Channel) int {
		return strings.Compare(a.Name, b.Name)
	})
	return found, nil
}

type message struct {
	Channel string `json:"channel"`
	Text    string `json:"text"`
	Thread  string `json:"thread_ts,omitempty"`
}

// Post sends text to a channel, or as an answer to a message there.
func (a *App) Post(
	ctx context.Context, to domain.Thread, text string,
) (domain.Thread, error) {
	var posted struct {
		Message string `json:"ts"`
	}
	err := a.send(ctx, "chat.postMessage",
		message{Channel: to.Channel, Text: text, Thread: to.Message}, &posted)
	var why refusal
	if errors.As(err, &why) {
		switch why {
		case "not_in_channel", "channel_not_found", "no_permission", "is_archived":
			err = domain.ErrNotInvited
		}
	}
	if err != nil {
		return domain.Thread{}, err
	}
	if to.Message == "" {
		to.Message = posted.Message
	}
	return to, nil
}
