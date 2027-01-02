// Package books asks the Books app for someone's library, for the apps that run
// on their own.
package books

import (
	"bytes"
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
	// ErrNoKey is returned when this app has no key for Books.
	ErrNoKey = errors.New("no key to ask Books with")
	// ErrBadAnswer is returned when Books doesn't answer as expected.
	ErrBadAnswer = errors.New("no usable answer from Books")
	// ErrRefused is returned when Books refuses this app or the person.
	ErrRefused = errors.New("refused by Books")
	// ErrNotFound is returned when the book is not in the person's library.
	ErrNotFound = errors.New("book not found")
	// ErrExternalNotFound is returned for a provider reference no provider resolves.
	ErrExternalNotFound = errors.New("external book not found")
)

// LibraryBook is one library entry as Learning paths shows it.
type LibraryBook struct {
	Title           string `json:"title"`
	Status          string `json:"status"`
	ProgressPercent int    `json:"progressPercent"`
	CoverURL        string `json:"coverUrl"`
}

// Choice is a book that can be linked.
type Choice struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
}

// Client asks the Books app at address with the key this app has there.
type Client struct {
	address, key string
	http         *http.Client
}

// NewClient asks Books at address, such as http://books:8002.
func NewClient(address, key string) *Client {
	return &Client{
		address: address, key: key,
		http: httpclient.Instrument("books", &http.Client{
			Timeout: askTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}),
	}
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	if c.key == "" {
		return ErrNoKey
	}
	var body io.Reader = http.NoBody
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.address+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("asking Books: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("%w: status %d", ErrRefused, res.StatusCode)
	}
	if out == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	limited := io.LimitReader(res.Body, maxAnswerBytes)
	if err = json.NewDecoder(limited).Decode(out); err != nil {
		return fmt.Errorf("%w: %w", ErrBadAnswer, err)
	}
	return nil
}

func personPath(userID, rest string) string {
	return "/books/people/" + url.PathEscape(userID) + rest
}

// GetLibraryBook returns one of a person's library entries.
func (c *Client) GetLibraryBook(
	ctx context.Context, userID string, bookID uuid.UUID,
) (LibraryBook, error) {
	var out LibraryBook
	err := c.do(ctx, http.MethodGet,
		personPath(userID, "/library/"+url.PathEscape(bookID.String())), nil, &out)
	return out, err
}

// EnsureLibraryBook adds an external provider reference to a person's library.
func (c *Client) EnsureLibraryBook(
	ctx context.Context, userID, provider, providerID, shelf string,
) (uuid.UUID, error) {
	var out struct {
		ID uuid.UUID `json:"id"`
	}
	err := c.do(ctx, http.MethodPost, personPath(userID, "/library"), map[string]string{
		"provider": provider, "providerId": providerID, "shelf": shelf,
	}, &out)
	if errors.Is(err, ErrNotFound) {
		return uuid.Nil, ErrExternalNotFound
	}
	return out.ID, err
}

// SearchLibrary searches a person's own library by title or author.
func (c *Client) SearchLibrary(
	ctx context.Context, userID, query string,
) ([]Choice, error) {
	var out []Choice
	path := personPath(userID, "/library/search") + "?" +
		url.Values{"query": {query}}.Encode()
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
