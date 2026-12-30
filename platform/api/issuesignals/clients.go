// Package issuesignals builds the shared GitHub and Sentry clients for an app
// that asks Connections for its platform tokens and owns its monitoring scope.
package issuesignals

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"golang.org/x/oauth2"

	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/platform/api/connections"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/github"
	"tools.xdoubleu.com/platform/api/oauthconn"
	"tools.xdoubleu.com/platform/api/sentryapi"
)

// Scope is the admin-picked monitoring scope an app owns. Credentials never
// live here: they are fetched from Connections for each call.
type Scope struct {
	GitHubRepo     string
	SentryOrg      string
	SentryProjects []string
}

type githubConfigJSON struct {
	Repo string `json:"repo"`
}

type sentryConfigJSON struct {
	Org      string   `json:"org"`
	Projects []string `json:"projects"`
}

type configStore struct {
	githubRepo     string
	sentryOrg      string
	sentryProjects []string
}

func (c configStore) Get(
	_ context.Context, provider domain.OAuthProvider,
) (*oauth2.Token, *domain.OAuthConnection, error) {
	var raw json.RawMessage
	switch provider {
	case domain.OAuthProviderGithub:
		if c.githubRepo == "" {
			return nil, nil, database.ErrResourceNotFound
		}
		encoded, err := json.Marshal(githubConfigJSON{Repo: c.githubRepo})
		if err != nil {
			return nil, nil, err
		}
		raw = encoded
	case domain.OAuthProviderSentry:
		if c.sentryOrg == "" || len(c.sentryProjects) == 0 {
			return nil, nil, database.ErrResourceNotFound
		}
		encoded, err := json.Marshal(sentryConfigJSON{
			Org: c.sentryOrg, Projects: c.sentryProjects,
		})
		if err != nil {
			return nil, nil, err
		}
		raw = encoded
	case domain.OAuthProviderTodoist:
		return nil, nil, database.ErrResourceNotFound
	}
	//nolint:exhaustruct //only Provider and Config matter to the clients
	return nil, &domain.OAuthConnection{Provider: provider, Config: raw}, nil
}

func tokenFunc(
	conn *connections.Client, site string,
) oauthconn.TokenFunc {
	return func(ctx context.Context) (string, error) {
		if conn == nil {
			return "", oauthconn.ErrNotConnected
		}
		token, err := conn.PlatformToken(ctx, site)
		if errors.Is(err, connections.ErrNotConnected) {
			return "", oauthconn.ErrNotConnected
		}
		return token, err
	}
}

// NewClients builds the GitHub and Sentry clients with tokens from Connections
// at address/key, reading the picked identifiers from scope.
func NewClients(
	logger *slog.Logger, connectionsAddress, connectionsKey string, scope Scope,
) (github.Client, sentryapi.Client) {
	conn := connections.NewClient(connectionsAddress, connectionsKey)
	store := configStore{
		githubRepo:     scope.GitHubRepo,
		sentryOrg:      scope.SentryOrg,
		sentryProjects: scope.SentryProjects,
	}
	gh := github.New(
		logger,
		tokenFunc(conn, string(domain.OAuthProviderGithub)),
		store,
	)
	sentry := sentryapi.New(
		logger,
		tokenFunc(conn, string(domain.OAuthProviderSentry)),
		store,
	)
	return gh, sentry
}
