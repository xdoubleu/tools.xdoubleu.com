// Package consumptionclient asks another app for what Taste needs: consumed
// items, backlogs, catalog lookups and the two writes Taste may make.
package consumptionclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"tools.xdoubleu.com/common/api/consumption"
	"tools.xdoubleu.com/common/api/kit/httpclient"
)

const (
	askTimeout     = 30 * time.Second
	maxAnswerBytes = 4 << 20
)

const queryTitle = "title"

var (
	errNoKey     = errors.New("no key to ask the app with")
	errRefused   = errors.New("refused by the app")
	errBadAnswer = errors.New("no usable answer from the app")
)

// Client asks one app at address, with the key Taste has there.
type Client struct {
	name, address, key string
	http               *http.Client
}

// NewClient asks the app called name at address, such as http://books:8002.
func NewClient(name, address, key string) *Client {
	return &Client{
		name: name, address: address, key: key,
		http: httpclient.Instrument(name, &http.Client{
			Timeout: askTimeout,
			// The key is for this app alone.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}),
	}
}

// GetName is the app's name, so a client can be a Taste source.
func (c *Client) GetName() string { return c.name }

// ListConsumption returns what userID consumed in this app.
func (c *Client) ListConsumption(
	ctx context.Context, userID string,
) ([]consumption.Event, error) {
	var events []consumption.Event
	err := c.get(ctx, "/people/"+url.PathEscape(userID)+"/consumption", &events)
	return events, err
}

// ListBacklog returns the items waiting for userID in this app.
func (c *Client) ListBacklog(
	ctx context.Context, userID string,
) ([]consumption.BacklogItem, error) {
	var items []consumption.BacklogItem
	err := c.get(ctx, "/people/"+url.PathEscape(userID)+"/backlog", &items)
	return items, err
}

// ListSharedSubjects returns the shared lists of this app that have items.
func (c *Client) ListSharedSubjects(ctx context.Context) ([]string, error) {
	var subjects []string
	err := c.get(ctx, "/movies/shared-subjects", &subjects)
	return subjects, err
}

// FindBook looks a book up by title and author.
func (c *Client) FindBook(
	ctx context.Context, userID, title, author string,
) (*consumption.CatalogMatch, error) {
	return c.find(ctx, "/people/"+url.PathEscape(userID)+"/books/find",
		url.Values{queryTitle: {title}, "author": {author}},
	)
}

// FindTitle looks a movie or series up.
func (c *Client) FindTitle(
	ctx context.Context, userID, mediaType, title string, year int,
) (*consumption.CatalogMatch, error) {
	return c.find(ctx, "/people/"+url.PathEscape(userID)+"/movies/find",
		url.Values{
			"mediaType": {mediaType},
			queryTitle:  {title},
			"year":      {strconv.Itoa(year)},
		},
	)
}

// FindGame looks a game up by title.
func (c *Client) FindGame(
	ctx context.Context, userID, title string,
) (*consumption.CatalogMatch, error) {
	return c.find(ctx, "/people/"+url.PathEscape(userID)+"/games/find",
		url.Values{queryTitle: {title}},
	)
}

// FindSource confirms a site exists for a feed.
func (c *Client) FindSource(
	ctx context.Context, userID, title, siteURL string,
) (*consumption.CatalogMatch, error) {
	return c.find(ctx, "/people/"+url.PathEscape(userID)+"/feeds/find",
		url.Values{queryTitle: {title}, "url": {siteURL}},
	)
}

// WantBook adds a book by its catalog ref to userID's reading list.
func (c *Client) WantBook(ctx context.Context, userID, ref string) error {
	return c.post(ctx, "/people/"+url.PathEscape(userID)+"/books/want",
		map[string]string{"ref": ref})
}

// WantTitle adds a title by its catalog ref to userID's want list.
func (c *Client) WantTitle(ctx context.Context, userID, ref string) error {
	return c.post(ctx, "/people/"+url.PathEscape(userID)+"/movies/want",
		map[string]string{"ref": ref})
}

// MarkBookSeen logs a book by its catalog ref as read.
func (c *Client) MarkBookSeen(
	ctx context.Context, userID, ref string, seen consumption.Seen,
) error {
	return c.post(ctx, "/people/"+url.PathEscape(userID)+"/books/seen",
		seenRequest{Ref: ref, Rating: seen.Rating, UnknownDate: seen.UnknownDate})
}

// MarkTitleSeen logs a title by its catalog ref as watched.
func (c *Client) MarkTitleSeen(
	ctx context.Context, userID, ref string, seen consumption.Seen,
) error {
	return c.post(ctx, "/people/"+url.PathEscape(userID)+"/movies/seen",
		seenRequest{Ref: ref, Rating: seen.Rating, UnknownDate: seen.UnknownDate})
}

type seenRequest struct {
	Ref         string `json:"ref"`
	Rating      int    `json:"rating"`
	UnknownDate bool   `json:"unknownDate"`
}

func (c *Client) find(
	ctx context.Context, path string, query url.Values,
) (*consumption.CatalogMatch, error) {
	var match *consumption.CatalogMatch
	err := c.get(ctx, path+"?"+query.Encode(), &match)
	return match, err
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	if c.key == "" {
		return errNoKey
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.address+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("asking %s: %w", c.name, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNoContent {
		return nil
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: status %d", errRefused, res.StatusCode)
	}
	body := io.LimitReader(res.Body, maxAnswerBytes)
	if err = json.NewDecoder(body).Decode(out); err != nil {
		return fmt.Errorf("%w: %w", errBadAnswer, err)
	}
	return nil
}

func (c *Client) post(ctx context.Context, path string, in any) error {
	if c.key == "" {
		return errNoKey
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPut, c.address+path, bytes.NewReader(raw),
	)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("asking %s: %w", c.name, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("%w: status %d", errRefused, res.StatusCode)
	}
	return nil
}
