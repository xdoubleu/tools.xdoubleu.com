// Package connections asks the Connections app, for the apps that run on their own.
package connections

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"tools.xdoubleu.com/kit/api/httpclient"
)

const (
	// askTimeout is longer than Connections itself takes at most, 10 seconds.
	askTimeout = 15 * time.Second
	// maxSubject is what Connections accepts, in characters.
	maxSubject = 200
)

var (
	// ErrNoMail is for someone who can't get mail from this app: there is no
	// address, or they may not use the app anymore. Trying again doesn't help.
	ErrNoMail = errors.New("this person can't get mail")
	// ErrNotConnected means the platform has no connected account at the site.
	ErrNotConnected = errors.New("connections: not connected")

	// ErrNotConnected is for someone who has not connected that service, or may
	// not use the app anymore.
	ErrNotConnected = errors.New("this person has not connected it")
	// ErrNoKey is for an app that has no key to ask Connections with.
	ErrNoKey   = errors.New("no key to ask Connections with")
	errRefused = errors.New("refused by Connections")
)

// Client asks the Connections app at address, with the key this app has there.
type Client struct {
	address, key string
	http         *http.Client
}

// NewClient asks the Connections app at address, such as http://connections:8002.
func NewClient(address, key string) *Client {
	return &Client{
		address: address, key: key,
		http: httpclient.Instrument("connections", &http.Client{
			Timeout: askTimeout,
			// The key is for Connections alone.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}),
	}
}

// Mail sends userID a mail in plain text. Connections knows the address; this app
// doesn't.
func (c *Client) Mail(ctx context.Context, userID, subject, text string) error {
	return c.send(ctx, "/people/"+url.PathEscape(userID)+"/mail", subject, text)
}

// PlatformToken returns the platform's token at site, such as "github" or
// "sentry". It asks Connections every time and keeps nothing.
func (c *Client) PlatformToken(ctx context.Context, site string) (string, error) {
	if c.address == "" || c.key == "" {
		return "", ErrNotConnected
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet,
		c.address+"/platform/"+url.PathEscape(site)+"/token", nil,
	)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	res, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("asking Connections: %w", err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		var body struct {
			Token string `json:"token"`
		}
		if decErr := json.NewDecoder(res.Body).Decode(&body); decErr != nil {
			return "", fmt.Errorf("reading token from Connections: %w", decErr)
		}
		if body.Token == "" {
			return "", errors.New("connections returned an empty token")
		}
		return body.Token, nil
	case http.StatusNotFound:
		return "", ErrNotConnected
	default:
		return "", fmt.Errorf("%w: status %d", errRefused, res.StatusCode)
	}
}

// MailToAddress sends email an invite mail. Connections checks that the verified
// address belongs to someone before sending it.
func (c *Client) MailToAddress(
	ctx context.Context, email, subject, text string,
) error {
	body, err := json.Marshal(map[string]string{
		"email": email, "subject": subject, "text": text,
	})
	if err != nil {
		return err
	}
	return c.post(ctx, "/mail", body)
}

func (c *Client) send(ctx context.Context, path, subject, text string) error {
	if short := []rune(subject); len(short) > maxSubject {
		subject = string(short[:maxSubject])
	}
	body, err := json.Marshal(map[string]string{"subject": subject, "text": text})
	if err != nil {
		return err
	}
	return c.post(ctx, path, body)
}

func (c *Client) post(ctx context.Context, path string, body []byte) error {
	if c.key == "" {
		return ErrNoKey
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.address+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("asking Connections: %w", err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNoContent:
		return nil
	case http.StatusNotFound:
		return ErrNoMail
	default:
		return fmt.Errorf("%w: status %d", errRefused, res.StatusCode)
	}
}

// PersonalToken returns what person connected at site, such as for Steam the
// account's ID. ErrNotConnected means there is none to use now.
func (c *Client) PersonalToken(
	ctx context.Context, userID, site string,
) (string, error) {
	if c.key == "" {
		return "", ErrNoKey
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.address+"/people/"+url.PathEscape(userID)+"/"+url.PathEscape(site)+"/token",
		nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	res, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("asking Connections: %w", err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		var body struct {
			Token string `json:"token"`
		}
		if decodeErr := json.NewDecoder(res.Body).Decode(&body); decodeErr != nil {
			return "", fmt.Errorf("reading Connections answer: %w", decodeErr)
		}
		return body.Token, nil
	case http.StatusNotFound:
		return "", ErrNotConnected
	default:
		return "", fmt.Errorf("%w: status %d", errRefused, res.StatusCode)
	}
}

// People returns the people who have a working connection at site.
func (c *Client) People(ctx context.Context, site string) ([]string, error) {
	if c.key == "" {
		return nil, ErrNoKey
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.address+"/people/"+url.PathEscape(site), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("asking Connections: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", errRefused, res.StatusCode)
	}
	var people []string
	if decodeErr := json.NewDecoder(res.Body).Decode(&people); decodeErr != nil {
		return nil, fmt.Errorf("reading Connections answer: %w", decodeErr)
	}
	return people, nil
}
