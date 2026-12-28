package sites

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/oauth2"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
)

var errNoPermission = errors.New("came back without permission")

// cancel returns the request that cancels a token.
type cancel func(token string, app *oauth2.Config) (method, address string, body any)

type oauthSite struct {
	config *oauth2.Config
	comma  bool
	cancel cancel
	client *http.Client
}

func (s oauthSite) SignIn(state string) string {
	if s.comma {
		return s.config.AuthCodeURL(state,
			oauth2.SetAuthURLParam("scope", strings.Join(s.config.Scopes, ",")))
	}
	return s.config.AuthCodeURL(state)
}

func (s oauthSite) Finish(
	ctx context.Context, _ string, answer url.Values,
) (*oauth2.Token, error) {
	code := answer.Get("code")
	if code == "" {
		return nil, errNoPermission
	}
	return s.config.Exchange(s.with(ctx), code)
}

// Renew also works for a token that is still good for a while.
func (s oauthSite) Renew(
	ctx context.Context, old *oauth2.Token,
) (*oauth2.Token, error) {
	if old.RefreshToken == "" {
		return nil, domain.ErrWithdrawn
	}
	//nolint:exhaustruct // without the old token it has to ask for a new one
	token, err := s.config.TokenSource(
		s.with(ctx), &oauth2.Token{RefreshToken: old.RefreshToken},
	).Token()
	var refused *oauth2.RetrieveError
	if errors.As(err, &refused) && refused.ErrorCode == "invalid_grant" {
		return nil, domain.ErrWithdrawn
	}
	return token, err
}

func (s oauthSite) Cancel(ctx context.Context, token *oauth2.Token) error {
	if s.cancel == nil {
		return domain.ErrCannotCancel
	}
	method, address, body := s.cancel(token.AccessToken, s.config)
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(s.config.ClientID, s.config.ClientSecret)
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("cancelling a token: status %d", res.StatusCode)
	}
	return nil
}

func (s oauthSite) Scopes() []string { return s.config.Scopes }

func (s oauthSite) with(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, s.client)
}

// cancelAtGitHub: https://docs.github.com/en/rest/apps/oauth-applications
func cancelAtGitHub(token string, app *oauth2.Config) (string, string, any) {
	return http.MethodDelete,
		"https://api.github.com/applications/" + url.PathEscape(app.ClientID) + "/token",
		map[string]string{"access_token": token}
}

// cancelAtTodoist: https://developer.todoist.com/api/v1/ (Revoke Token).
func cancelAtTodoist(token string, _ *oauth2.Config) (string, string, any) {
	return http.MethodPost, "https://api.todoist.com/api/v1/revoke",
		map[string]string{"token": token, "token_type_hint": "access_token"}
}
