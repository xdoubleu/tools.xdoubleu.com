package githubapp_test

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccessCoveredRepo(t *testing.T) {
	key, pkcs1, _ := newKey(t)
	f := newFake(t, key)
	c := newClient(t, f, pkcs1)

	got, err := c.Access(t.Context(), "xdoubleu", "skills")
	require.NoError(t, err)
	assert.True(t, got.Covered)
	assert.Empty(t, got.InstallURL)
}

func TestAccessUncoveredRepoLinksTheInstallationSettings(t *testing.T) {
	key, pkcs1, _ := newKey(t)
	f := newFake(t, key)
	f.installStatus = http.StatusNotFound
	f.mux.HandleFunc("GET /users/{owner}/installation",
		func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w,
				`{"html_url":"https://github.com/settings/installations/777"}`)
		})
	c := newClient(t, f, pkcs1)

	got, err := c.Access(t.Context(), "xdoubleu", "skills")
	require.NoError(t, err)
	assert.False(t, got.Covered)
	assert.Equal(t, "https://github.com/settings/installations/777", got.InstallURL)
}

func TestAccessWithoutAnInstallationLinksTheAppInstallPage(t *testing.T) {
	key, pkcs1, _ := newKey(t)
	f := newFake(t, key)
	f.installStatus = http.StatusNotFound
	f.mux.HandleFunc("GET /users/{owner}/installation",
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	f.mux.HandleFunc("GET /app", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"html_url":"https://github.com/apps/factory/"}`)
	})
	c := newClient(t, f, pkcs1)

	got, err := c.Access(t.Context(), "someone", "else")
	require.NoError(t, err)
	assert.False(t, got.Covered)
	assert.Equal(t, "https://github.com/apps/factory/installations/new", got.InstallURL)
}

func TestAccessUncoveredWithNoLinkFromGitHub(t *testing.T) {
	key, pkcs1, _ := newKey(t)
	f := newFake(t, key)
	f.installStatus = http.StatusNotFound
	f.mux.HandleFunc("GET /users/{owner}/installation",
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	f.mux.HandleFunc("GET /app",
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	c := newClient(t, f, pkcs1)

	got, err := c.Access(t.Context(), "someone", "else")
	require.NoError(t, err)
	assert.False(t, got.Covered)
	assert.Empty(t, got.InstallURL)
}

func TestAccessErrorsAreNotAnAnswer(t *testing.T) {
	key, pkcs1, _ := newKey(t)
	f := newFake(t, key)
	f.installStatus = http.StatusBadGateway
	c := newClient(t, f, pkcs1)

	_, err := c.Access(t.Context(), "xdoubleu", "skills")
	require.Error(t, err)
	_, err = c.Access(t.Context(), "xdoubleu", "../x")
	require.Error(t, err)
}
