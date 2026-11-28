package slack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"

	"tools.xdoubleu.com/internal/kit/httpclient"
)

const postMessageURL = "https://slack.com/api/chat.postMessage"

// Bot posts as a Slack app (chat:write) to one channel, which unlike an incoming
// webhook returns the message's ts, so replies can thread under it. It is safe for
// concurrent use.
type Bot struct {
	token   string
	channel string
	url     string
	http    *httpclient.Client
	log     *slog.Logger
	wg      sync.WaitGroup
}

// NewBot returns a Bot, or nil when the token or channel is empty.
func NewBot(token, channel string, logger *slog.Logger) *Bot {
	return newBot(token, channel, postMessageURL, logger, nil)
}

func newBot(
	token, channel, url string,
	logger *slog.Logger,
	hc *http.Client,
) *Bot {
	if token == "" || channel == "" {
		return nil
	}
	return &Bot{
		token: token, channel: channel, url: url,
		http: httpclient.New(httpclient.Config{
			Name: "slack-bot", Logger: logger, MaxAttempts: sendAttempts, HTTPClient: hc,
		}),
		log: logger,
		wg:  sync.WaitGroup{},
	}
}

// Post sends text to the bot's channel, as a reply when threadTS is not empty. It
// returns the channel and the message's ts.
func (b *Bot) Post(
	ctx context.Context,
	text, threadTS string,
) (string, string, error) {
	payload := map[string]string{"channel": b.channel, "text": text}
	if threadTS != "" {
		payload["thread_ts"] = threadTS
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", "", fmt.Errorf("encoding the message: %w", err)
	}
	sendCtx, cancel := context.WithTimeout(ctx, postTimeout)
	defer cancel()
	resp, err := b.http.Do(sendCtx, httpclient.NewRequest(http.MethodPost, b.url).
		SetHeader("Content-Type", "application/json; charset=utf-8").
		SetHeader("Authorization", "Bearer "+b.token).SetBody(body))
	if err != nil {
		return "", "", fmt.Errorf("posting to Slack: %w", err)
	}
	var out struct {
		OK      bool   `json:"ok"`
		Error   string `json:"error"`
		Channel string `json:"channel"`
		TS      string `json:"ts"`
	}
	if err = json.Unmarshal(resp.Body, &out); err != nil {
		return "", "", fmt.Errorf("reading Slack's answer (status %d): %w",
			resp.StatusCode, err)
	}
	if !out.OK {
		return "", "", errors.New("Slack refused the message: " + out.Error)
	}
	return out.Channel, out.TS, nil
}

// Notify posts text to the channel without making the caller wait: a notification
// must never slow or fail the work it reports.
func (b *Bot) Notify(ctx context.Context, text string) {
	ctx = context.WithoutCancel(ctx)
	b.wg.Go(func() {
		if _, _, err := b.Post(ctx, text, ""); err != nil {
			b.log.Warn("could not post to Slack", "error", err.Error())
		}
	})
}

// Wait blocks until every notification handed to Notify has been tried.
func (b *Bot) Wait() { b.wg.Wait() }

// Reply posts text under the message threadTS without making the caller wait.
func (b *Bot) Reply(ctx context.Context, text, threadTS string) {
	ctx = context.WithoutCancel(ctx)
	b.wg.Go(func() {
		if _, _, err := b.Post(ctx, text, threadTS); err != nil {
			b.log.Warn("could not reply in Slack", "error", err.Error())
		}
	})
}
