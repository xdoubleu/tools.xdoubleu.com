// Package sites signs in at the other services, and out again.
package sites

import (
	"net/http"

	"golang.org/x/oauth2"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/apps/connections/api/internal/services"
	"tools.xdoubleu.com/platform/api/github"
	"tools.xdoubleu.com/platform/api/sentryapi"
)

// All returns every service that has been set up. address is our own, where
// people come back.
func All(
	address string, registered map[domain.Site]domain.Registration,
	client *http.Client,
) map[domain.Site]services.Site {
	all := make(map[domain.Site]services.Site)
	all[domain.Steam] = steam{address: address, client: client}
	for name, made := range map[domain.Site]struct {
		config func(id, secret, apiURL string) *oauth2.Config
		// comma is for a service that wants no spaces between scopes.
		comma  bool
		cancel cancel
	}{
		domain.GitHub:  {github.OAuthConfig, false, cancelAtGitHub},
		domain.Sentry:  {sentryapi.OAuthConfig, false, nil},
		domain.Todoist: {todoist, true, cancelAtTodoist},
	} {
		app := registered[name]
		if app.ID == "" || app.Secret == "" {
			continue
		}
		config := made.config(app.ID, app.Secret, "")
		config.RedirectURL = callback(address, name)
		all[name] = oauthSite{
			config: config, comma: made.comma, cancel: made.cancel, client: client,
		}
	}
	return all
}

func callback(address string, site domain.Site) string {
	return address + "/callback/" + string(site)
}

// todoist asks what Learning paths needs: tasks and projects, also deleting.
func todoist(id, secret, _ string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     id,
		ClientSecret: secret,
		//nolint:exhaustruct,gosec // addresses, not credentials
		Endpoint: oauth2.Endpoint{
			AuthURL:  "https://app.todoist.com/oauth/authorize",
			TokenURL: "https://api.todoist.com/oauth/access_token",
		},
		RedirectURL: "",
		Scopes:      []string{"data:read_write", "data:delete", "project:delete"},
	}
}
