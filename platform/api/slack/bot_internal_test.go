package slack

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestABotNeedsATokenAndAChannel(t *testing.T) {
	assert.Nil(t, NewBot("", "C1", quiet()))
	assert.Nil(t, NewBot("xoxb-1", "", quiet()))
	assert.NotNil(t, NewBot("xoxb-1", "C1", quiet()))
}

func TestPostSendsTheTokenAndThreadsAReply(t *testing.T) {
	var mu sync.Mutex
	var bodies, auths []string
	srv := httptest.NewTLSServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			bodies = append(bodies, string(body))
			auths = append(auths, r.Header.Get("Authorization"))
			mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":true,"channel":"C1","ts":"1700.01"}`))
		}),
	)
	t.Cleanup(srv.Close)
	bot := newBot("xoxb-1", "C1", srv.URL, quiet(), srv.Client())

	channel, ts, err := bot.Post(context.Background(), "root", "")
	require.NoError(t, err)
	assert.Equal(t, "C1", channel)
	assert.Equal(t, "1700.01", ts)
	_, _, err = bot.Post(context.Background(), "reply", "1700.01")
	require.NoError(t, err)

	assert.Equal(t, `{"channel":"C1","text":"root"}`, bodies[0])
	assert.Equal(t, `{"channel":"C1","text":"reply","thread_ts":"1700.01"}`, bodies[1])
	assert.Equal(t, []string{"Bearer xoxb-1", "Bearer xoxb-1"}, auths)
}

func TestPostReportsSlackRefusingTheMessage(t *testing.T) {
	srv := httptest.NewTLSServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"ok":false,"error":"channel_not_found"}`))
		}),
	)
	t.Cleanup(srv.Close)
	bot := newBot("xoxb-1", "C1", srv.URL, quiet(), srv.Client())

	_, _, err := bot.Post(context.Background(), "x", "")
	require.ErrorContains(t, err, "channel_not_found")

	_, _, err = newBot("t", "C1", "https://127.0.0.1:1/x", quiet(), nil).
		Post(context.Background(), "x", "")
	require.Error(t, err)
}

func TestPostRejectsAnAnswerThatIsNotJSON(t *testing.T) {
	srv := httptest.NewTLSServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<html>`))
		}),
	)
	t.Cleanup(srv.Close)
	bot := newBot("xoxb-1", "C1", srv.URL, quiet(), srv.Client())
	_, _, err := bot.Post(context.Background(), "x", "")
	require.Error(t, err)
}

func TestBotNotifyPostsInTheBackground(t *testing.T) {
	var mu sync.Mutex
	var got []string
	srv := httptest.NewTLSServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			got = append(got, string(body))
			mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":false,"error":"x"}`))
		}),
	)
	t.Cleanup(srv.Close)
	bot := newBot("xoxb-1", "C1", srv.URL, quiet(), srv.Client())
	bot.Notify(context.Background(), "hello")
	bot.Wait()
	assert.Equal(t, []string{`{"channel":"C1","text":"hello"}`}, got)
}
