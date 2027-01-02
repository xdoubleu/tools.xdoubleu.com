// Package feeds asks the Feeds app for someone's feed items, for the apps that
// run on their own.
package feeds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/common/api/kit/httpclient"
)

const (
	askTimeout     = 10 * time.Second
	maxAnswerBytes = 1 << 20
)

var (
	// ErrNoKey is returned when this app has no key for Feeds.
	ErrNoKey = errors.New("no key to ask Feeds with")
	// ErrBadAnswer is returned when Feeds doesn't answer as expected.
	ErrBadAnswer = errors.New("no usable answer from Feeds")
	// ErrRefused is returned when Feeds refuses this app or the person.
	ErrRefused = errors.New("refused by Feeds")
	// ErrNotFound is returned when the item is not one of the person's.
	ErrNotFound = errors.New("feed item not found")
)

// Item is one feed item as Learning paths shows it.
type Item struct {
	Title      string `json:"title"`
	SourceURL  string `json:"sourceUrl"`
	Read       bool   `json:"read"`
	Bookmarked bool   `json:"bookmarked"`
}

// Choice is a feed item that can be linked.
type Choice struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
}

// Client asks the Feeds app at address with the key this app has there.
type Client struct {
	address, key string
	http         *http.Client
}

// NewClient asks Feeds at address, such as http://feeds:8002.
func NewClient(address, key string) *Client {
	return &Client{
		address: address, key: key,
		http: httpclient.Instrument("feeds", &http.Client{
			Timeout: askTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}),
	}
}

func (c *Client) do(ctx context.Context, path string, out any) error {
	if c.key == "" {
		return ErrNoKey
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, c.address+path, http.NoBody)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("asking Feeds: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: status %d", ErrRefused, res.StatusCode)
	}
	limited := io.LimitReader(res.Body, maxAnswerBytes)
	if err = json.NewDecoder(limited).Decode(out); err != nil {
		return fmt.Errorf("%w: %w", ErrBadAnswer, err)
	}
	return nil
}

func personPath(userID, rest string) string {
	return "/feeds/people/" + url.PathEscape(userID) + rest
}

// GetItem returns one of a person's feed items.
func (c *Client) GetItem(
	ctx context.Context, userID string, itemID uuid.UUID,
) (Item, error) {
	var out Item
	err := c.do(ctx, personPath(userID, "/items/"+url.PathEscape(itemID.String())), &out)
	return out, err
}

// SearchItems searches a person's own feed items by title.
func (c *Client) SearchItems(
	ctx context.Context, userID, query string,
) ([]Choice, error) {
	var out []Choice
	path := personPath(userID, "/items/search") + "?" +
		url.Values{"query": {query}}.Encode()
	if err := c.do(ctx, path, &out); err != nil {
		return nil, err
	}
	return out, nil
}
