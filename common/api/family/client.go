package family

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/common/api/kit/httpclient"
)

const (
	askTimeout     = 5 * time.Second
	maxAnswerBytes = 1 << 20
)

var (
	errNoKey     = errors.New("no key to ask Family with")
	errBadAnswer = errors.New("no usable answer from Family")
)

// Client asks the Family app who shares with whom, for an app that runs on its own.
// It keeps no answers: someone who leaves a family is out of it at once. Without an
// answer it fails, because guessing could show one person's data to another.
type Client struct {
	address, key string
	http         *http.Client
}

// NewClient asks the Family app at address, such as http://family:8002, with the
// key this app has there.
func NewClient(address, key string) *Client {
	return &Client{
		address: address, key: key,
		http: httpclient.Instrument("family", &http.Client{
			Timeout: askTimeout,
			// The key is for Family alone.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}),
	}
}

type answer struct {
	ID      uuid.UUID `json:"id"`
	Members []string  `json:"members"`
}

// EnsureFamily returns the family userID is in; Family makes one for who has none.
func (c *Client) EnsureFamily(ctx context.Context, userID string) (uuid.UUID, error) {
	family, err := c.of(ctx, userID)
	return family.ID, err
}

// People returns userID and everyone who is in a family with them now, userID
// first.
func (c *Client) People(ctx context.Context, userID string) ([]string, error) {
	family, err := c.of(ctx, userID)
	if err != nil {
		return nil, err
	}
	others := slices.DeleteFunc(family.Members, func(id string) bool {
		return id == userID
	})
	return append([]string{userID}, others...), nil
}

func (c *Client) of(ctx context.Context, userID string) (answer, error) {
	var found answer
	if c.key == "" {
		return found, errNoKey
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.address+"/people/"+url.PathEscape(userID)+"/family", nil)
	if err != nil {
		return found, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	res, err := c.http.Do(req)
	if err != nil {
		return found, fmt.Errorf("asking Family: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return found, fmt.Errorf("%w: status %d", errBadAnswer, res.StatusCode)
	}
	body := io.LimitReader(res.Body, maxAnswerBytes)
	if err = json.NewDecoder(body).Decode(&found); err != nil {
		return answer{}, fmt.Errorf("%w: %w", errBadAnswer, err)
	}
	if found.ID == uuid.Nil || !slices.Contains(found.Members, userID) {
		return answer{}, fmt.Errorf("%w: not about this person", errBadAnswer)
	}
	return found, nil
}
