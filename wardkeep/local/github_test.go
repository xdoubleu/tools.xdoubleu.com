//nolint:exhaustruct // fixtures set only the fields a case needs
package local_test

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/githubapp"
	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/runner"
	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/sqlite"
)

func testKey(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	return string(pem.EncodeToMemory(&pem.Block{
		Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key),
	}))
}

// fakeGitHub serves the few endpoints the App client calls.
func fakeGitHub(t *testing.T, merged string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/{o}/{r}/installation",
		func(w http.ResponseWriter, r *http.Request) {
			if r.PathValue("r") == "missing" {
				http.NotFound(w, r)
				return
			}
			_, _ = io.WriteString(w, `{"id":7}`)
		})
	mux.HandleFunc("POST /app/installations/7/access_tokens",
		func(w http.ResponseWriter, _ *http.Request) {
			exp := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
			_, _ = io.WriteString(w, `{"token":"ghs_scoped","expires_at":"`+exp+`"}`)
		})
	mux.HandleFunc("GET /repos/{o}/{r}/pulls",
		func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("state") == "closed" {
				_, _ = io.WriteString(w, merged)
				return
			}
			_, _ = io.WriteString(w, `[]`)
		})
	mux.HandleFunc("GET /repos/{o}/{r}/pulls/{n}/files",
		func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `[{"filename":"cmd/main.go"}]`)
		})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func newSvc(t *testing.T) *services.Services {
	t.Helper()
	store, err := sqlite.Open(t.Context(), t.TempDir()+"/db")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	return local.NewServices(store, nil)
}

func putGitHub(
	t *testing.T,
	h http.Handler,
	browser bool,
	body string,
) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(
		http.MethodPut, "/local/github-app", strings.NewReader(body))
	req.Host = "127.0.0.1:7878"
	if browser {
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestWithoutAnAppTrackingIsOffAndSaysWhy(t *testing.T) {
	svc := newSvc(t)
	gh, err := local.NewGitHubSettings(svc, memSecrets{})
	require.NoError(t, err)

	status := gh.Status()
	assert.False(t, status.Configured)
	assert.Contains(t, status.Reason, "no GitHub App")
	assert.Nil(t, svc.GitHub.Get())
	_, err = gh.Token(t.Context(), "o", "r")
	require.ErrorIs(t, err, local.ErrNoPush)

	n, err := svc.Jobs.PollPullRequests(t.Context())
	require.NoError(t, err)
	assert.Zero(t, n)
}

func TestSavingAnAppTurnsTrackingOnAndKeepsTheKeyInTheKeychain(t *testing.T) {
	svc := newSvc(t)
	secrets := memSecrets{}
	gh, err := local.NewGitHubSettings(svc, secrets)
	require.NoError(t, err)
	h := local.NewHandler(local.HandlerDeps{
		Svc: svc, Logger: slog.New(slog.DiscardHandler), GitHub: gh,
	})
	key := testKey(t)

	body, err := json.Marshal(map[string]string{
		"appId": "42", "privateKey": key, "webhookSecret": "s3cret",
	})
	require.NoError(t, err)

	assert.Equal(t, http.StatusForbidden, putGitHub(t, h, false, string(body)).Code,
		"a script may not hand the board a key")
	assert.Equal(t, http.StatusBadRequest, putGitHub(t, h, true, "{").Code)
	assert.Equal(t, http.StatusBadRequest,
		putGitHub(t, h, true, `{"appId":"42","privateKey":"nope"}`).Code)
	assert.Empty(t, secrets)

	rec := putGitHub(t, h, true, string(body))
	require.Equal(t, http.StatusOK, rec.Code)
	var status local.GitHubStatus
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &status))
	assert.True(t, status.Configured)
	assert.True(t, status.Webhook)
	assert.Equal(t, "42", status.AppID)
	assert.NotContains(t, rec.Body.String(), "PRIVATE")
	assert.Equal(t, key, secrets["github-app-key"])
	assert.NotNil(t, svc.GitHub.Get())

	get := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/local/github-app", nil)
	req.Host = "localhost:7878"
	h.ServeHTTP(get, req)
	assert.JSONEq(t, rec.Body.String(), get.Body.String())

	// A restart loads it again.
	again, err := local.NewGitHubSettings(newSvc(t), secrets)
	require.NoError(t, err)
	assert.True(t, again.Status().Configured)
}

func TestAStoredAppThatNoLongerParsesLeavesTrackingOff(t *testing.T) {
	gh, err := local.NewGitHubSettings(newSvc(t), memSecrets{
		"github-app-id": "1", "github-app-key": "garbage",
	})
	require.Error(t, err)
	assert.False(t, gh.Status().Configured)
}

func TestAppPushTokensAreScopedAndAnUninstalledRepoIsRefused(t *testing.T) {
	srv := fakeGitHub(t, `[]`)
	svc := newSvc(t)
	gh, err := local.NewGitHubSettings(svc, memSecrets{}, githubapp.WithBaseURL(srv.URL))
	require.NoError(t, err)
	require.NoError(t, gh.Save("42", testKey(t), ""))

	login := &fakeExec{out: "gho_host"}
	push := local.AppOrLogin{App: gh, Login: local.GHLogin{Exec: login}}
	token, err := push.Token(t.Context(), "acme", "widgets")
	require.NoError(t, err)
	assert.Equal(t, "ghs_scoped", token)
	assert.Nil(t, login.argv, "the host login is not used once an App is set")

	_, err = push.Token(t.Context(), "acme", "missing")
	require.Error(t, err)
	assert.True(t, runner.PushUnavailable(err))
}

func TestWithoutAnAppPushFallsBackToTheHostLogin(t *testing.T) {
	gh, err := local.NewGitHubSettings(newSvc(t), memSecrets{})
	require.NoError(t, err)
	login := local.GHLogin{Exec: &fakeExec{out: "gho_host"}}
	push := local.AppOrLogin{App: gh, Login: login}
	token, err := push.Token(t.Context(), "acme", "widgets")
	require.NoError(t, err)
	assert.Equal(t, "gho_host", token)
}

func TestPollingAMergedPullRequestMovesItsTaskToTesting(t *testing.T) {
	merged := `[{"html_url":"https://github.com/acme/widgets/pull/9","title":"Do it",` +
		`"body":"Task: Do it (T-1)","merged_at":"2026-12-01T00:00:00Z",` +
		`"merge_commit_sha":"abc123","head":{"ref":"agent/t1"}}]`
	srv := fakeGitHub(t, merged)
	svc := newSvc(t)
	actor := models.Actor{Kind: models.ActorHuman, ID: "local", Browser: true, Admin: true}
	repo, err := svc.Repos.Create(t.Context(), actor, services.RepoInput{
		Owner: "acme", Name: "widgets", DefaultBranch: "main", TimeLimitMinutes: 30,
	})
	require.NoError(t, err)
	task, err := svc.Board.CreateTask(t.Context(), actor, repo.ID, services.TaskInput{
		Title: "Do it", Status: models.StatusBacklog,
	})
	require.NoError(t, err)
	_, err = svc.Board.MoveTask(
		t.Context(), actor, task.ID.String(), models.StatusInProgress, nil)
	require.NoError(t, err)

	gh, err := local.NewGitHubSettings(svc, memSecrets{}, githubapp.WithBaseURL(srv.URL))
	require.NoError(t, err)
	require.NoError(t, gh.Save("42", testKey(t), ""))

	_, err = svc.Jobs.PollPullRequests(t.Context())
	require.NoError(t, err)

	got, err := svc.Board.GetTask(t.Context(), actor, task.ID.String())
	require.NoError(t, err)
	assert.Equal(t, models.StatusTesting, got.Task.Status)
	assert.Equal(t, "abc123", got.Task.MergeSHA)
}

func TestTheWebhookSitsOutsideTheHostCheckAndNeedsItsSignature(t *testing.T) {
	svc := newSvc(t)
	secrets := memSecrets{}
	gh, err := local.NewGitHubSettings(svc, secrets)
	require.NoError(t, err)
	h := local.NewHandler(local.HandlerDeps{
		Svc: svc, Logger: slog.New(slog.DiscardHandler), GitHub: gh,
	})

	deliver := func(sig string) int {
		req := httptest.NewRequest(
			http.MethodPost, "/github-webhook", strings.NewReader("{}"))
		req.Host = "board.example.com"
		req.Header.Set("X-GitHub-Event", "ping")
		req.Header.Set("X-Hub-Signature-256", sig)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	assert.Equal(t, http.StatusServiceUnavailable, deliver(""), "off without a secret")

	secrets["github-webhook-secret"] = "s3cret"
	mac := hmac.New(sha256.New, []byte("s3cret"))
	mac.Write([]byte("{}"))
	assert.Equal(t, http.StatusUnauthorized, deliver("sha256=00"))
	assert.Equal(t, http.StatusNoContent,
		deliver("sha256="+hex.EncodeToString(mac.Sum(nil))))

	// The board itself stays closed to a foreign host.
	req := httptest.NewRequest(http.MethodGet, "/local/github-app", nil)
	req.Host = "board.example.com"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestTheMonitoringReaderExistsOnlyWithAnApp(t *testing.T) {
	gh, err := local.NewGitHubSettings(newSvc(t), memSecrets{})
	require.NoError(t, err)
	assert.Nil(t, gh.Reader())

	require.NoError(t, gh.Save("42", testKey(t), ""))

	assert.NotNil(t, gh.Reader())
}

func TestPollingClosesTheGiveUpTaskOfAPullRequestNoLongerOpen(t *testing.T) {
	srv := fakeGitHub(t, `[]`)
	svc := newSvc(t)
	actor := models.Actor{Kind: models.ActorHuman, ID: "local", Browser: true, Admin: true}
	repo, err := svc.Repos.Create(t.Context(), actor, services.RepoInput{
		Owner: "acme", Name: "widgets", DefaultBranch: "main", TimeLimitMinutes: 30,
	})
	require.NoError(t, err)
	newTask := func(title, body string) string {
		task, createErr := svc.Board.CreateTask(t.Context(), actor, repo.ID,
			services.TaskInput{
				Title: title, Body: body, Labels: []string{"routine-found"},
				Status: models.StatusBacklog,
			})
		require.NoError(t, createErr)
		return task.ID.String()
	}
	gone := newTask("Pull request 9 still fails ci-pass",
		"Fix it by hand.\n\n(lingering:https://github.com/acme/widgets/pull/9@abc)")
	other := newTask("Unrelated", "Not a give-up task.")

	gh, err := local.NewGitHubSettings(svc, memSecrets{}, githubapp.WithBaseURL(srv.URL))
	require.NoError(t, err)
	require.NoError(t, gh.Save("42", testKey(t), ""))
	_, err = svc.Jobs.PollPullRequests(t.Context())
	require.NoError(t, err)

	status := func(id string) models.Status {
		got, getErr := svc.Board.GetTask(t.Context(), actor, id)
		require.NoError(t, getErr)
		return got.Task.Status
	}
	assert.Equal(t, models.StatusDone, status(gone))
	assert.Equal(t, models.StatusBacklog, status(other))
}
