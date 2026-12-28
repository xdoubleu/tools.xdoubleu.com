// Package pocketid asks Pocket ID in which groups someone is, as the gateway
// does. Apps also ask for tokens when nobody is there, so the gateway can't say.
package pocketid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/google/uuid"
)

const maxAnswer = 1 << 20

var errNoKey = errors.New("no address or key for Pocket ID")

// People are those in Pocket ID.
type People struct {
	address, key string
	client       *http.Client
}

// New returns the people at address. Without a key it knows nobody.
func New(address, key string, client *http.Client) *People {
	return &People{address: address, key: key, client: client}
}

// Groups returns the groups of person: none for someone who is disabled or
// doesn't exist, and an error when Pocket ID gives no clear answer.
func (p *People) Groups(ctx context.Context, person string) ([]string, error) {
	if p.address == "" || p.key == "" {
		return nil, errNoKey
	}
	// It becomes part of the address.
	id, err := uuid.Parse(person)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, p.address+"/api/admin/users/"+id.String(), nil,
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Api-Key", p.key)
	res, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("pocket id answered %d", res.StatusCode)
	}
	var user struct {
		ID         string `json:"id"`
		Disabled   bool   `json:"disabled"`
		UserGroups []struct {
			Name string `json:"name"`
		} `json:"userGroups"`
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).
		Decode(&user); err != nil {
		return nil, err
	}
	if user.ID != id.String() {
		return nil, errors.New("pocket id answered about someone else")
	}
	if user.Disabled {
		return nil, nil
	}
	groups := make([]string, 0, len(user.UserGroups))
	for _, group := range user.UserGroups {
		groups = append(groups, group.Name)
	}
	return groups, nil
}
