package githubapp

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// Access is whether the App's installation covers a repository. InstallURL is
// where its owner adds it, set only when it isn't covered and GitHub told us.
type Access struct {
	Covered    bool
	InstallURL string
}

// Access reports whether the App can reach owner/repo. The App can't add a repo
// to its own installation (that takes a user's token), so an uncovered repo comes
// back with the installation's settings page, where adding it is one click.
func (c *Client) Access(ctx context.Context, owner, repo string) (Access, error) {
	if !validName(owner) || !validName(repo) {
		return Access{}, errors.New("github: invalid repository name")
	}
	jwt, err := c.appJWT()
	if err != nil {
		return Access{}, err
	}
	_, err = c.installationID(ctx, jwt, owner, repo)
	if errors.Is(err, ErrNotInstalled) {
		return Access{Covered: false, InstallURL: c.settingsURL(ctx, jwt, owner)}, nil
	}
	if err != nil {
		return Access{}, err
	}
	return Access{Covered: true, InstallURL: ""}, nil
}

// settingsURL is the page where owner's installation takes more repositories, or
// the App's install page when owner has no installation yet. Empty when GitHub
// gives neither.
func (c *Client) settingsURL(ctx context.Context, jwt, owner string) string {
	var inst struct {
		HTMLURL string `json:"html_url"`
	}
	status, err := c.do(ctx, http.MethodGet, "/users/"+owner+"/installation",
		jwt, nil, &inst)
	if err == nil && inst.HTMLURL != "" {
		return inst.HTMLURL
	}
	if status != http.StatusNotFound {
		return ""
	}
	var app struct {
		HTMLURL string `json:"html_url"`
	}
	if _, err = c.do(ctx, http.MethodGet, "/app", jwt, nil, &app); err != nil ||
		app.HTMLURL == "" {
		return ""
	}
	return strings.TrimSuffix(app.HTMLURL, "/") + "/installations/new"
}
