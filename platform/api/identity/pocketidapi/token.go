// Package pocketidapi gets tokens for Pocket ID's own API and proxies the admin
// reads the gateway needs.
package pocketidapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	scope             = "users:read"
	maxAnswer         = 1 << 20
	tokenRefresh      = 30 * time.Second
	tokenRefreshParts = 2
)

var ErrNoCredentials = errors.New("no address or credentials for Pocket ID")

// Source fetches and caches client-credentials tokens for Pocket ID's API.
type Source struct {
	address, resource, clientID, clientSecret string
	client                                    *http.Client
	mu                                        sync.Mutex
	token                                     string
	expires                                   time.Time
	now                                       func() time.Time
}

// NewTokenSource returns tokens for resource at address, using the client.
func NewTokenSource(
	address, resource, clientID, clientSecret string, client *http.Client,
) *Source {
	//nolint:exhaustruct // the token cache starts empty
	return &Source{
		address: address, resource: resource,
		clientID: clientID, clientSecret: clientSecret,
		client: client, now: time.Now,
	}
}

// Token returns a current bearer token, fetching a new one before the old one
// ends.
func (s *Source) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if s.token != "" && now.Before(s.expires) {
		return s.token, nil
	}
	if s.address == "" || s.resource == "" || s.clientID == "" || s.clientSecret == "" {
		return "", ErrNoCredentials
	}
	form := url.Values{
		"grant_type": {"client_credentials"},
		"resource":   {s.resource},
		"scope":      {scope},
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, s.address+"/api/oidc/token", strings.NewReader(form.Encode()),
	)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(s.clientID, s.clientSecret)
	res, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("pocket id token answered %d", res.StatusCode)
	}
	var answer struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&answer)
	if err != nil {
		return "", fmt.Errorf("pocket id token: %w", err)
	}
	if answer.AccessToken == "" || answer.ExpiresIn <= 0 {
		return "", errors.New("pocket id token answer has no token or expiry")
	}
	lifetime := time.Duration(answer.ExpiresIn) * time.Second
	leeway := min(tokenRefresh, lifetime/tokenRefreshParts)
	s.token = answer.AccessToken
	s.expires = now.Add(lifetime - leeway)
	return s.token, nil
}

// Forget drops token if it is still the one cached.
func (s *Source) Forget(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token == token {
		s.token = ""
	}
}
