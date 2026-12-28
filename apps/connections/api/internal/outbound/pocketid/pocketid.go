// Package pocketid asks Pocket ID who someone is and in which groups, as the
// gateway does. Apps also ask when nobody is there, so the gateway can't say.
package pocketid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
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

// Person returns who has this ID: nobody for someone who is disabled or doesn't
// exist, and an error when Pocket ID gives no clear answer.
func (p *People) Person(ctx context.Context, person string) (domain.Person, error) {
	nobody := domain.Person{ID: "", Email: "", Groups: nil}
	if p.address == "" || p.key == "" {
		return nobody, errNoKey
	}
	// It becomes part of the address.
	id, err := uuid.Parse(person)
	if err != nil {
		return nobody, err
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, p.address+"/api/admin/users/"+id.String(), nil,
	)
	if err != nil {
		return nobody, err
	}
	req.Header.Set("X-Api-Key", p.key)
	res, err := p.client.Do(req)
	if err != nil {
		return nobody, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nobody, nil
	}
	if res.StatusCode != http.StatusOK {
		return nobody, fmt.Errorf("pocket id answered %d", res.StatusCode)
	}
	var user struct {
		ID            string `json:"id"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"emailVerified"`
		Disabled      bool   `json:"disabled"`
		UserGroups    []struct {
			Name string `json:"name"`
		} `json:"userGroups"`
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).
		Decode(&user); err != nil {
		return nobody, err
	}
	if user.ID != id.String() {
		return nobody, errors.New("pocket id answered about someone else")
	}
	if user.Disabled {
		return nobody, nil
	}
	groups := make([]string, 0, len(user.UserGroups))
	for _, group := range user.UserGroups {
		groups = append(groups, group.Name)
	}
	found := domain.Person{ID: user.ID, Email: "", Groups: groups}
	if user.EmailVerified {
		found.Email = user.Email
	}
	return found, nil
}
