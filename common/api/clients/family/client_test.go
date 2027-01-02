package family_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/clients/family"
)

func answering(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	return server.URL
}

func TestClientAsksWithItsKey(t *testing.T) {
	const me, other = "11111111-1111-4111-8111-111111111111", "other"
	id := uuid.New()
	address := answering(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer the key", r.Header.Get("Authorization"))
		assert.Equal(t, "/people/"+me+"/family", r.URL.Path)
		_, _ = w.Write([]byte(
			`{"id":"` + id.String() + `","members":["` + other + `","` + me + `"]}`))
	})
	client := family.NewClient(address, "the key")

	people, err := client.People(t.Context(), me)
	require.NoError(t, err)
	assert.Equal(t, []string{me, other}, people)
	got, err := client.EnsureFamily(t.Context(), me)
	require.NoError(t, err)
	assert.Equal(t, id, got)
}

// Whatever goes wrong, nobody is taken for family.
func TestClientFailsWithoutAUsableAnswer(t *testing.T) {
	id := uuid.NewString()
	says := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}
	}
	elsewhere := answering(t, func(http.ResponseWriter, *http.Request) {
		t.Error("the key went to another address")
	})
	for name, h := range map[string]http.HandlerFunc{
		"refused":      says(http.StatusUnauthorized, ""),
		"broken":       says(http.StatusInternalServerError, ""),
		"no JSON":      says(http.StatusOK, "<html>"),
		"empty":        says(http.StatusOK, "{}"),
		"someone else": says(http.StatusOK, `{"id":"`+id+`","members":["other"]}`),
		"no family":    says(http.StatusOK, `{"members":["me"]}`),
		"sent on": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, elsewhere, http.StatusFound)
		},
	} {
		t.Run(name, func(t *testing.T) {
			client := family.NewClient(answering(t, h), "the key")
			people, err := client.People(t.Context(), "me")
			require.Error(t, err)
			assert.Empty(t, people)
			got, err := client.EnsureFamily(t.Context(), "me")
			require.Error(t, err)
			assert.Equal(t, uuid.Nil, got)
		})
	}
}

func TestClientFailsWithoutKeyOrFamily(t *testing.T) {
	address := answering(t, func(http.ResponseWriter, *http.Request) {
		t.Error("asked without a key")
	})
	_, err := family.NewClient(address, "").People(t.Context(), "me")
	require.Error(t, err)

	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	_, err = family.NewClient(gone.URL, "the key").People(t.Context(), "me")
	require.Error(t, err)
	_, err = family.NewClient("://", "the key").People(t.Context(), "me")
	require.Error(t, err)
}
