package local_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/local"
)

func sentryServer(t *testing.T, body string) (*httptest.Server, *[]string) {
	t.Helper()
	var seen []string
	srv := httptest.NewTLSServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			seen = append(seen, r.URL.Path+"?"+r.URL.RawQuery+" "+
				r.Header.Get("Authorization"))
			_, _ = w.Write([]byte(body))
		}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

func sentrySource(
	srv *httptest.Server, token string, tokenErr error,
) local.SentrySource {
	return local.SentrySource{
		Config: func() local.SentryConfig {
			return local.SentryConfig{
				BaseURL: srv.URL + "/", Org: "acme", Projects: []string{"web", "api"},
			}
		},
		Token:  func() (string, error) { return token, tokenErr },
		Client: srv.Client(),
	}
}

func TestSentryListsUnresolvedIssuesOfEachProject(t *testing.T) {
	srv, seen := sentryServer(t, `[
	 {"title":"boom","level":"error","permalink":"https://sentry.io/i/1",
	  "firstSeen":"2026-12-01T10:00:00Z"},
	 {"title":"hm","level":"warning","permalink":"javascript:alert(1)",
	  "firstSeen":"2026-12-02T10:00:00Z"}]`)

	issues, err := sentrySource(srv, "tok", nil).Issues(t.Context())
	require.NoError(t, err)
	require.Len(t, issues, 4)
	assert.Equal(t, "web: boom", issues[0].Title)
	assert.Equal(t, local.SeverityError, issues[0].Severity)
	assert.Equal(t, "https://sentry.io/i/1", issues[0].Link)
	assert.Equal(t, local.SeverityWarning, issues[1].Severity)
	assert.Equal(t, "/", issues[1].Link, "only web links reach the page")
	assert.Equal(t, []string{
		"/api/0/projects/acme/web/issues/?query=is%3Aunresolved Bearer tok",
		"/api/0/projects/acme/api/issues/?query=is%3Aunresolved Bearer tok",
	}, *seen)
}

func TestSentryIsOffUntilConfiguredWithAToken(t *testing.T) {
	srv, _ := sentryServer(t, `[]`)
	_, err := sentrySource(srv, "", local.ErrNoSecret).Issues(t.Context())
	require.ErrorIs(t, err, local.ErrSourceOff)

	src := sentrySource(srv, "t", nil)
	src.Config = func() local.SentryConfig {
		return local.SentryConfig{BaseURL: "", Org: "", Projects: nil}
	}
	_, err = src.Issues(t.Context())
	require.ErrorIs(t, err, local.ErrSourceOff)

	e := newMonitorEnv(t)
	rep, err := e.monitor(src).Report(t.Context())
	require.NoError(t, err)
	assert.Len(t, rep.Sections, 1, "an off source is left out")
}

func TestSentryErrors(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "no", http.StatusUnauthorized)
		}))
	t.Cleanup(srv.Close)
	_, err := sentrySource(srv, "t", nil).Issues(t.Context())
	require.ErrorContains(t, err, "401")

	bad, _ := sentryServer(t, `not json`)
	_, err = sentrySource(bad, "t", nil).Issues(t.Context())
	require.ErrorContains(t, err, "read issues")

	_, err = sentrySource(bad, "", assert.AnError).Issues(t.Context())
	require.ErrorIs(t, err, assert.AnError)
}

func TestSentryDialRefusesNonPublicAddresses(t *testing.T) {
	srv, _ := sentryServer(t, `[]`)
	src := sentrySource(srv, "t", nil)
	src.Client = local.SafeClient(false)
	_, err := src.Issues(t.Context())
	require.ErrorContains(t, err, "non-public")

	src.Client = local.SafeClient(true)
	tr, ok := src.Client.Transport.(*http.Transport)
	require.True(t, ok)
	trusted, ok := srv.Client().Transport.(*http.Transport)
	require.True(t, ok)
	tr.TLSClientConfig = trusted.TLSClientConfig
	_, err = src.Issues(t.Context())
	require.NoError(t, err)
}

func TestSentryConfigValidation(t *testing.T) {
	ok := local.SentryConfig{BaseURL: "", Org: "acme", Projects: []string{"web"}}
	assert.True(t, ok.Valid())
	for name, c := range map[string]local.SentryConfig{
		"http":       {BaseURL: "http://s.example", Org: "acme", Projects: []string{"web"}},
		"no org":     {BaseURL: "", Org: "", Projects: []string{"web"}},
		"no project": {BaseURL: "", Org: "acme", Projects: nil},
		"slash":      {BaseURL: "", Org: "a/b", Projects: []string{"web"}},
		"bad proj":   {BaseURL: "", Org: "acme", Projects: []string{"../x"}},
		"query":      {BaseURL: "https://s.example?x", Org: "acme", Projects: []string{"w"}},
	} {
		assert.False(t, c.Valid(), name)
	}
}

func TestSettingsKeepSentryInConfigAndTokenInKeychain(t *testing.T) {
	env := newSettingsEnv(t)
	body := `{"org":"acme","projects":["web"],"token":"sekret"}`

	code, _ := env.do(t, "PUT", "/settings/api/sentry", body, false)
	assert.Equal(t, http.StatusForbidden, code)
	code, _ = env.do(t, "PUT", "/settings/api/sentry",
		`{"org":"a/b","projects":["w"]}`, true)
	assert.Equal(t, http.StatusBadRequest, code)

	code, _ = env.do(t, "PUT", "/settings/api/sentry", body, true)
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, "sekret", env.secrets["sentry-token"])

	code, out := env.do(t, "GET", "/settings/api", "", true)
	require.Equal(t, http.StatusOK, code)
	assert.Contains(t, out, `"org":"acme"`)
	assert.Contains(t, out, `"tokenSet":true`)
	assert.False(t, strings.Contains(out, "sekret"))

	code, _ = env.do(t, "PUT", "/settings/api/sentry",
		`{"org":"acme","projects":["web","api"]}`, true)
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, "sekret", env.secrets["sentry-token"], "no token keeps the saved one")
	cfg, err := local.LoadConfig(env.path)
	require.NoError(t, err)
	assert.Equal(t, []string{"web", "api"}, cfg.Sentry.Projects)
}
