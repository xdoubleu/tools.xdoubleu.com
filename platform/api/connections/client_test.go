package connections_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/connections"
)

func answering(t *testing.T, h http.HandlerFunc) *connections.Client {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	return connections.NewClient(server.URL, "the key")
}

func TestMailAsksWithItsKey(t *testing.T) {
	var got struct {
		Subject string `json:"subject"`
		Text    string `json:"text"`
	}
	client := answering(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer the key", r.Header.Get("Authorization"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Equal(t, "POST /people/me/mail", r.Method+" "+r.URL.Path)
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		w.WriteHeader(http.StatusNoContent)
	})
	require.NoError(t, client.Mail(t.Context(), "me", "Hello", "How are you?"))
	assert.Equal(t, "Hello", got.Subject)
	assert.Equal(t, "How are you?", got.Text)

	require.NoError(t, client.Mail(t.Context(), "me", strings.Repeat("é", 300), "x"))
	assert.Equal(t, strings.Repeat("é", 200), got.Subject, "Connections takes no more")
}

func TestMailSaysWhenItWasNotSent(t *testing.T) {
	for status, noMail := range map[int]bool{
		http.StatusNotFound:            true,
		http.StatusOK:                  false,
		http.StatusFound:               false,
		http.StatusUnauthorized:        false,
		http.StatusConflict:            false,
		http.StatusInternalServerError: false,
	} {
		client := answering(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(status)
		})
		err := client.Mail(t.Context(), "me", "Hello", "x")
		require.Error(t, err, status)
		if noMail {
			require.ErrorIs(t, err, connections.ErrNoMail)
		} else {
			require.NotErrorIs(t, err, connections.ErrNoMail)
		}
	}
	require.Error(t, connections.NewClient("http://127.0.0.1:1", "the key").
		Mail(t.Context(), "me", "Hello", "x"))
	require.Error(t, connections.NewClient(":", "the key").
		Mail(t.Context(), "me", "Hello", "x"))
	require.Error(t, connections.NewClient("http://127.0.0.1:1", "").
		Mail(t.Context(), "me", "Hello", "x"))
}

func TestMailToAddressAsksWithItsKey(t *testing.T) {
	var got map[string]string
	client := answering(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer the key", r.Header.Get("Authorization"))
		assert.Equal(t, "POST /mail", r.Method+" "+r.URL.Path)
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		w.WriteHeader(http.StatusNoContent)
	})
	require.NoError(t, client.MailToAddress(
		t.Context(), "friend@example.com", "Hello", "Join us"))
	assert.Equal(t, map[string]string{
		"email": "friend@example.com", "subject": "Hello", "text": "Join us",
	}, got)
}
