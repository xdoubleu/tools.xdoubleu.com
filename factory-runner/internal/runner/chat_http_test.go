package runner_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func TestEndChatSendsTheReportAndReturnsKeepWorktree(t *testing.T) {
	var body map[string]string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/factory.v1.RunnerService/EndChat", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		_, _ = w.Write([]byte(`{"keepWorktree":true}`))
	})

	keep, err := c.EndChat(context.Background(), "frt_x", "c1", "left a file")

	require.NoError(t, err)
	assert.True(t, keep)
	assert.Equal(t, map[string]string{"chatId": "c1", "report": "left a file"}, body)
}

func TestListStoppedChatsReturnsTheClosedOnes(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/factory.v1.RunnerService/ListStoppedChats", r.URL.Path)
		_, _ = w.Write([]byte(`{"chats":[{"chatId":"c1","keepWorktree":true}]}`))
	})

	got, err := c.ListStoppedChats(context.Background(), "frt_x", []string{"c1", "c2"})

	require.NoError(t, err)
	assert.Equal(t, []runner.StoppedChat{{ChatID: "c1", KeepWorktree: true}}, got)
}

func TestDialChatReadsFramesAndWritesUpdates(t *testing.T) {
	updates := make(chan runner.ChatUpdate, 1)
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/factory/chats/c1/runner", r.URL.Path)
		assert.Equal(t, "Bearer frt_x", r.Header.Get("Authorization"))
		assert.Equal(t, "3", r.URL.Query().Get("after"))
		conn, err := websocket.Accept(w, r, nil)
		require.NoError(t, err)
		require.NoError(t, wsjson.Write(r.Context(), conn,
			runner.ChatFrame{Seq: 4, Kind: "user_message", Payload: "hi", State: ""}))
		var u runner.ChatUpdate
		require.NoError(t, wsjson.Read(r.Context(), conn, &u))
		updates <- u
	})

	conn, err := c.DialChat(context.Background(), "frt_x", "c1", 3)
	require.NoError(t, err)
	defer conn.Close()
	f, err := conn.Read(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 4, f.Seq)
	assert.Equal(t, "hi", f.Payload)

	want := runner.ChatUpdate{
		State: "idle", Events: []runner.ChatEvent{{Kind: "text", Payload: "ok"}},
	}
	require.NoError(t, conn.Write(context.Background(), want))
	assert.Equal(t, want, <-updates)
}

func TestARefusedChatSocketIsADialErrorTheRunnerCanTell(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusNotFound} {
		srv := httptest.NewServer(http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", code) },
		))
		c := runner.NewClient(srv.URL, "1")

		_, err := c.DialChat(context.Background(), "frt_x", "c1", 0)

		assert.True(t, runner.ChatGone(err), code)
		srv.Close()
	}
}
