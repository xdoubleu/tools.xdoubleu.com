package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
)

// movedFeedsOn is what the old server has of Feeds, with Feeds' own database.
func movedFeedsOn(t *testing.T) (movedFeeds, *pgxpool.Pool) {
	t.Helper()
	_, name := serviceDBNames(t)
	_, err := testApp.db.Exec(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)
	own := serviceDBPool(t, "", name)
	cfg := testApp.config
	cfg.FeedsDBDsn = serviceDBURL(t, "", name)
	require.NoError(t, standalone(t, "feeds").ApplyMigrations(t.Context(), own))
	moved := newMovedFeeds(
		t.Context(), testApp.auth, logging.NewNopLogger(), cfg, testApp.db)
	t.Cleanup(func() { _ = moved.Shutdown(t.Context()) })
	return moved, own
}

func TestMovedFeedsReadsTheOwnDatabase(t *testing.T) {
	moved, own := movedFeedsOn(t)
	userID, subject := linkedPerson(t)
	unlinked := subjectOf(t, freshTestUser(t))
	item := uuid.New()
	exec1(t, own, `
		WITH feed AS (
			INSERT INTO feeds.feeds (user_id, url, title, source_type)
			VALUES ('`+subject+`', 'https://example.com/rss', 'Blog', 'rss')
			RETURNING id
		)
		INSERT INTO feeds.items (id, feed_id, guid, title, source_url, read_at)
		SELECT gen_random_uuid(), id, 'read', 'Read', '', now() FROM feed
		UNION ALL
		SELECT '`+item.String()+`', id, 'new', 'New', '', NULL FROM feed`)

	for person, count := range map[string]int{userID: 1, unlinked: 0} {
		unread, today, err := moved.BuildTodayUnread(t.Context(), person, 5)
		require.NoError(t, err)
		assert.Equal(t, count, unread)
		assert.Len(t, today, count)
		read, err := moved.ListConsumption(t.Context(), person)
		require.NoError(t, err)
		assert.Len(t, read, count)
		found, err := moved.FindSource(t.Context(), person, "Blog", "no address")
		require.NoError(t, err)
		assert.Nil(t, found)
	}
	got, err := moved.GetItemByID(t.Context(), userID, item)
	require.NoError(t, err)
	assert.Equal(t, "New", got.Title)
	_, err = moved.GetItemByID(t.Context(), unlinked, item)
	require.ErrorIs(t, err, errNotLinked)
}

func TestMovedFeedsFailsWithoutAnAnswer(t *testing.T) {
	moved, _ := movedFeedsOn(t)
	broken, cancel := context.WithCancel(t.Context())
	cancel()

	_, _, err := moved.BuildTodayUnread(broken, testUserID, 5)
	require.Error(t, err)
	_, err = moved.ListConsumption(broken, testUserID)
	require.Error(t, err)
	_, err = moved.FindSource(broken, testUserID, "Blog", "https://example.com")
	require.Error(t, err)
	_, err = moved.GetItemByID(broken, testUserID, uuid.New())
	require.Error(t, err)
}

// Newsletters that still come in at the old address reach Feeds as they were signed,
// and the sender hears what Feeds said.
func TestMovedFeedsPassesNewslettersOn(t *testing.T) {
	moved, _ := movedFeedsOn(t)
	const signed = `{"type":  "email.received"}`
	status := http.StatusOK
	feedsApp := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			assert.Equal(t, signed, string(body))
			assert.Equal(t, "POST /email/inbound", r.Method+" "+r.URL.Path)
			assert.Equal(t, "msg_1", r.Header.Get("Svix-Id"))
			assert.Equal(t, "17", r.Header.Get("Svix-Timestamp"))
			assert.Equal(t, "v1,x", r.Header.Get("Svix-Signature"))
			assert.Empty(t, r.Header.Get("Cookie"))
			w.WriteHeader(status)
		}))
	defer feedsApp.Close()
	assert.Equal(t, "https://feeds.xdoubleu.com/email/inbound", moved.inbound)

	signature := "v1,x"
	send := func(to, body string) int {
		moved.inbound = to
		mux := http.NewServeMux()
		moved.Routes("feeds",
			gate.New(mux, logging.NewNopLogger(), nil, access.Of("feeds")))
		r := httptest.NewRequest(
			http.MethodPost, "/feeds/email/inbound", strings.NewReader(body))
		r.Header.Set("Svix-Id", "msg_1")
		r.Header.Set("Svix-Timestamp", "17")
		r.Header.Set("Svix-Signature", signature)
		r.Header.Set("Cookie", "of=someone")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}
	inbound := feedsApp.URL + "/email/inbound"
	assert.Equal(t, http.StatusOK, send(inbound, signed))
	status = http.StatusUnauthorized
	assert.Equal(t, http.StatusUnauthorized, send(inbound, signed))
	assert.Equal(t, http.StatusRequestEntityTooLarge,
		send(inbound, strings.Repeat("x", maxNewsletterBytes+1)))
	assert.Equal(t, http.StatusBadGateway, send("http://127.0.0.1:1", signed))
	assert.Equal(t, http.StatusInternalServerError, send(":", signed))
	signature = ""
	assert.Equal(t, http.StatusUnauthorized, send("http://127.0.0.1:1", signed),
		"nothing is passed on without a signature")
}
