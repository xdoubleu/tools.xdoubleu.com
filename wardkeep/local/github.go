package local

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"tools.xdoubleu.com/wardkeep/githubapp"
	"tools.xdoubleu.com/wardkeep/runner"
	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/webhook"
)

// Secret names of the GitHub App, in the app's Keychain namespace.
const (
	itemGitHubAppID  = "github-app-id"
	itemGitHubAppPEM = "github-app-key"
	itemGitHubHook   = "github-webhook-secret"

	// pollEvery is how often linked pull requests are read with the App token.
	pollEvery = 5 * time.Minute

	maxSettingsBody = 64 << 10
)

// reasonNoApp is why pull requests aren't tracked without a GitHub App.
const reasonNoApp = "Pull request and deploy tracking is off: no GitHub App is " +
	"configured. Enter its id and private key in Settings."

// GitHubStatus is what Settings shows of the GitHub App.
type GitHubStatus struct {
	Configured bool `json:"configured"`
	// AppID is the App's id; the key is never read back.
	AppID string `json:"appId,omitempty"`
	// Webhook is whether a webhook secret is set.
	Webhook bool `json:"webhook"`
	// Reason is why tracking is off, empty while it is on.
	Reason string `json:"reason,omitempty"`
}

// GitHubSettings is the GitHub App entered in Settings: it keeps the id and key
// in the Keychain and gives the services the client they track pull requests with.
type GitHubSettings struct {
	svc     *services.Services
	secrets Secrets

	opts []githubapp.Option

	mu     sync.Mutex
	client *githubapp.Client
	appID  string
}

// NewGitHubSettings loads the App the Keychain holds, if any. A stored App that no
// longer parses leaves tracking off and is reported in the error.
func NewGitHubSettings(
	svc *services.Services,
	secrets Secrets,
	opts ...githubapp.Option,
) (*GitHubSettings, error) {
	g := &GitHubSettings{
		svc: svc, secrets: secrets, opts: opts, mu: sync.Mutex{}, client: nil, appID: "",
	}
	id, idErr := secrets.Get(itemGitHubAppID)
	key, keyErr := secrets.Get(itemGitHubAppPEM)
	if errors.Is(idErr, ErrNoSecret) || errors.Is(keyErr, ErrNoSecret) {
		return g, nil
	}
	if err := errors.Join(idErr, keyErr); err != nil {
		return g, err
	}
	if err := g.apply(id, key); err != nil {
		return g, fmt.Errorf("stored GitHub App: %w", err)
	}
	return g, nil
}

func (g *GitHubSettings) apply(id, key string) error {
	client, err := githubapp.New(id, key, g.opts...)
	if err != nil {
		return err
	}
	g.mu.Lock()
	g.client, g.appID = client, id
	g.mu.Unlock()
	g.svc.GitHub.Set(githubapp.NewPort(client))
	return nil
}

// Save checks the App's id and key, keeps them in the Keychain and turns tracking
// on. A webhook secret is kept when given; without one the webhook stays off.
func (g *GitHubSettings) Save(id, key, webhookSecret string) error {
	if _, err := githubapp.New(id, key, g.opts...); err != nil {
		return err
	}
	if err := g.secrets.Set(itemGitHubAppID, id); err != nil {
		return err
	}
	if err := g.secrets.Set(itemGitHubAppPEM, key); err != nil {
		return err
	}
	if webhookSecret != "" {
		if err := g.secrets.Set(itemGitHubHook, webhookSecret); err != nil {
			return err
		}
	}
	return g.apply(id, key)
}

// Status is what Settings shows.
func (g *GitHubSettings) Status() GitHubStatus {
	g.mu.Lock()
	id, on := g.appID, g.client != nil
	g.mu.Unlock()
	if !on {
		return GitHubStatus{Configured: false, AppID: "", Webhook: false, Reason: reasonNoApp}
	}
	_, err := g.secrets.Get(itemGitHubHook)
	return GitHubStatus{Configured: true, AppID: id, Webhook: err == nil, Reason: ""}
}

// Token implements PushCredentials with a token for owner/repo alone, or ErrNoPush
// without an App or where it isn't installed.
func (g *GitHubSettings) Token(
	ctx context.Context,
	owner, repo string,
) (string, error) {
	g.mu.Lock()
	client := g.client
	g.mu.Unlock()
	if client == nil {
		return "", ErrNoPush
	}
	token, err := client.InstallationToken(ctx, owner, repo)
	if errors.Is(err, githubapp.ErrNotInstalled) {
		return "", &runner.Error{
			Code:    "failed_precondition",
			Message: "the GitHub App isn't installed on " + owner + "/" + repo,
		}
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", services.ErrGitHubFailed, err)
	}
	return token.Value, nil
}

// Reader is the App's client for monitoring, or nil while none is set.
func (g *GitHubSettings) Reader() FindingsReader {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.client == nil {
		return nil
	}
	return g.client
}

// Configured is whether an App is set.
func (g *GitHubSettings) Configured() bool { return g.Status().Configured }

// AppOrLogin pushes with the App's scoped token when an App is configured, and
// with the host's login otherwise.
type AppOrLogin struct {
	App   *GitHubSettings
	Login PushCredentials
}

var _ PushCredentials = AppOrLogin{App: nil, Login: nil}

// Token implements PushCredentials.
func (p AppOrLogin) Token(ctx context.Context, owner, repo string) (string, error) {
	if p.App.Configured() {
		return p.App.Token(ctx, owner, repo)
	}
	return p.Login.Token(ctx, owner, repo)
}

// handleStatus serves GET /local/github-app.
func (g *GitHubSettings) handleStatus(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(g.Status())
}

type githubInput struct {
	AppID         string `json:"appId"`
	PrivateKey    string `json:"privateKey"`
	WebhookSecret string `json:"webhookSecret"`
}

// handleSave serves PUT /local/github-app. Only the board's own page may save: the
// key it takes can mint tokens that push to the repos.
func (g *GitHubSettings) handleSave(w http.ResponseWriter, r *http.Request) {
	if !actorFrom(r.Context()).Browser {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSettingsBody))
	var in githubInput
	if err != nil || json.Unmarshal(body, &in) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err = g.Save(in.AppID, in.PrivateKey, in.WebhookSecret); err != nil {
		if errors.Is(err, githubapp.ErrNotConfigured) {
			http.Error(w, "the App id or private key is not valid", http.StatusBadRequest)
			return
		}
		http.Error(w, "could not save", http.StatusInternalServerError)
		return
	}
	g.handleStatus(w, r)
}

// webhookHandler serves the GitHub webhook with the secret the Keychain holds now;
// without one it answers 503. GitHub's signature is its only authentication, so it
// sits outside the loopback host check: a tunnel to the board reaches it.
func (g *GitHubSettings) webhookHandler(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		secret, _ := g.secrets.Get(itemGitHubHook)
		recv := &webhook.Receiver{Jobs: g.svc.Jobs, Logger: logger, Secret: secret}
		recv.Handle(w, r)
	}
}

// PollPullRequests reads the linked pull requests every pollEvery until ctx ends;
// without an App it does nothing, as the services do.
func PollPullRequests(
	ctx context.Context,
	svc *services.Services,
	logger *slog.Logger,
) {
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	for {
		if n, err := svc.Jobs.PollPullRequests(ctx); err != nil {
			logger.ErrorContext(ctx, "polling pull requests", "error", err)
		} else if n > 0 {
			logger.InfoContext(ctx, "polled pull requests", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
