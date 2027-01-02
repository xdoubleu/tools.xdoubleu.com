package connections_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/clients/connections"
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

func TestPlatformTokenAsksWithItsKey(t *testing.T) {
	var gotPath string
	client := answering(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer the key", r.Header.Get("Authorization"))
		assert.Equal(t, http.MethodGet, r.Method)
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"token":"the token"}`))
	})
	token, err := client.PlatformToken(t.Context(), "github")
	require.NoError(t, err)
	assert.Equal(t, "the token", token)
	assert.Equal(t, "/platform/github/token", gotPath)
}

func TestPlatformTokenSaysWhenItIsNotConnected(t *testing.T) {
	for status, notConnected := range map[int]bool{
		http.StatusNotFound:            true,
		http.StatusForbidden:           false,
		http.StatusUnauthorized:        false,
		http.StatusInternalServerError: false,
		http.StatusFound:               false,
		http.StatusUnprocessableEntity: false,
		http.StatusServiceUnavailable:  false,
	} {
		client := answering(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
		})
		_, err := client.PlatformToken(t.Context(), "sentry")
		require.Error(t, err, status)
		assert.Equal(t, notConnected, errors.Is(err, connections.ErrNotConnected), status)
	}
	for _, client := range []*connections.Client{
		connections.NewClient("", "the key"),
		connections.NewClient("http://127.0.0.1:1", ""),
	} {
		_, err := client.PlatformToken(t.Context(), "github")
		require.ErrorIs(t, err, connections.ErrNotConnected)
	}
}

func TestPlatformTokenRejectsAnEmptyBody(t *testing.T) {
	client := answering(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	})
	_, err := client.PlatformToken(t.Context(), "github")
	require.Error(t, err)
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

func TestPersonalTokenAsksWithItsKey(t *testing.T) {
	client := answering(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer the key", r.Header.Get("Authorization"))
		assert.Equal(t, "GET /people/me/steam/token", r.Method+" "+r.URL.Path)
		_, _ = w.Write([]byte(`{"token":"76561198000000001"}`))
	})
	got, err := client.PersonalToken(t.Context(), "me", "steam")
	require.NoError(t, err)
	assert.Equal(t, "76561198000000001", got)

	for status, notConnected := range map[int]bool{
		http.StatusNotFound:            true,
		http.StatusOK:                  false,
		http.StatusFound:               false,
		http.StatusUnauthorized:        false,
		http.StatusConflict:            false,
		http.StatusInternalServerError: false,
	} {
		c := answering(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(status)
		})
		_, tokenErr := c.PersonalToken(t.Context(), "me", "steam")
		require.Error(t, tokenErr, status)
		if notConnected {
			require.ErrorIs(t, tokenErr, connections.ErrNotConnected)
		} else {
			require.NotErrorIs(t, tokenErr, connections.ErrNotConnected)
		}
	}
	_, err = connections.NewClient("http://127.0.0.1:1", "").
		PersonalToken(t.Context(), "me", "steam")
	require.ErrorIs(t, err, connections.ErrNoKey)
}

func TestPeopleListsThoseConnected(t *testing.T) {
	client := answering(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer the key", r.Header.Get("Authorization"))
		assert.Equal(t, "GET /people/steam", r.Method+" "+r.URL.Path)
		_, _ = w.Write([]byte(`["u1","u2"]`))
	})
	people, err := client.People(t.Context(), "steam")
	require.NoError(t, err)
	assert.Equal(t, []string{"u1", "u2"}, people)

	_, err = connections.NewClient("http://127.0.0.1:1", "").
		People(t.Context(), "steam")
	require.ErrorIs(t, err, connections.ErrNoKey)
}
