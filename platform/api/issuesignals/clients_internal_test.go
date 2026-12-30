package issuesignals

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/platform/api/connections"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/oauthconn"
)

func TestConfigStoreMapsOwnScope(t *testing.T) {
	store := configStore{
		githubRepo: "o/r", sentryOrg: "org", sentryProjects: []string{"p1", "p2"},
	}

	_, gh, err := store.Get(t.Context(), domain.OAuthProviderGithub)
	require.NoError(t, err)
	assert.JSONEq(t, `{"repo":"o/r"}`, string(gh.Config))

	_, sentry, err := store.Get(t.Context(), domain.OAuthProviderSentry)
	require.NoError(t, err)
	assert.JSONEq(t, `{"org":"org","projects":["p1","p2"]}`, string(sentry.Config))

	for _, provider := range []domain.OAuthProvider{
		domain.OAuthProviderGithub, domain.OAuthProviderSentry,
		domain.OAuthProviderTodoist,
	} {
		//nolint:exhaustruct //empty scope is the point
		_, _, err = (configStore{}).Get(t.Context(), provider)
		require.ErrorIs(t, err, database.ErrResourceNotFound, provider)
	}
	//nolint:exhaustruct //missing projects is the point
	_, _, err = (configStore{sentryOrg: "org"}).
		Get(t.Context(), domain.OAuthProviderSentry)
	require.ErrorIs(t, err, database.ErrResourceNotFound)
}

func TestTokenFuncAsksConnections(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/platform/github/token", r.URL.Path)
			assert.Equal(t, "Bearer app-key", r.Header.Get("Authorization"))
			_, _ = w.Write([]byte(`{"token":"from-connections"}`))
		}))
	t.Cleanup(server.Close)

	conn := connections.NewClient(server.URL, "app-key")
	token, err := tokenFunc(conn, "github")(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "from-connections", token)

	notFound := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
	t.Cleanup(notFound.Close)
	conn = connections.NewClient(notFound.URL, "app-key")
	_, err = tokenFunc(conn, "sentry")(t.Context())
	require.ErrorIs(t, err, oauthconn.ErrNotConnected)

	token, err = tokenFunc(nil, "github")(t.Context())
	require.ErrorIs(t, err, oauthconn.ErrNotConnected)
	assert.Empty(t, token)
}

func TestNewClientsBuildsBothFromOwnScope(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	gh, sentry := NewClients(logger, "http://127.0.0.1:1", "key", Scope{
		GitHubRepo: "o/r", SentryOrg: "org", SentryProjects: []string{"p1"},
	})
	require.NotNil(t, gh)
	require.NotNil(t, sentry)
}
