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
	"net/url"
	"strings"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/identity/pocketidapi"
)

const maxAnswer = 1 << 20

// People are those in Pocket ID.
type People struct {
	address string
	tokens  *pocketidapi.Source
	client  *http.Client
}

// New returns the people at address, using its own Pocket ID client. Without
// credentials it knows nobody.
func New(
	address, resource, clientID, clientSecret string, client *http.Client,
) *People {
	return &People{
		address: address,
		tokens: pocketidapi.NewTokenSource(
			address, resource, clientID, clientSecret, client,
		),
		client: client,
	}
}

type user struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"emailVerified"`
	Disabled      bool   `json:"disabled"`
	UserGroups    []struct {
		Name string `json:"name"`
	} `json:"userGroups"`
}

// Person returns who has this ID: nobody for someone who is disabled or doesn't
// exist, and an error when Pocket ID gives no clear answer.
func (p *People) Person(ctx context.Context, person string) (domain.Person, error) {
	nobody := domain.Person{ID: "", Email: "", Groups: nil}
	// It becomes part of the address.
	id, err := uuid.Parse(person)
	if err != nil {
		return nobody, err
	}
	var has user
	found, err := p.get(ctx, "/"+id.String(), &has)
	if err != nil || !found {
		return nobody, err
	}
	if has.ID != id.String() {
		return nobody, errors.New("pocket id answered about someone else")
	}
	if has.Disabled {
		return nobody, nil
	}
	groups := make([]string, 0, len(has.UserGroups))
	for _, group := range has.UserGroups {
		groups = append(groups, group.Name)
	}
	who := domain.Person{ID: has.ID, Email: "", Groups: access.Held(groups)}
	if has.EmailVerified {
		who.Email = has.Email
	}
	return who, nil
}

// ByEmail returns who has this verified address, or nobody.
func (p *People) ByEmail(ctx context.Context, email string) (domain.Person, error) {
	nobody := domain.Person{ID: "", Email: "", Groups: nil}
	var page struct {
		Data []user `json:"data"`
	}
	// Searching also finds addresses that only look like it.
	_, err := p.get(ctx, "?"+url.Values{"search": {email}}.Encode(), &page)
	if err != nil {
		return nobody, err
	}
	for _, user := range page.Data {
		if strings.EqualFold(user.Email, email) {
			who, unclear := p.Person(ctx, user.ID)
			if unclear != nil || !strings.EqualFold(who.Email, email) {
				return nobody, unclear
			}
			return who, nil
		}
	}
	return nobody, nil
}

// get reads what is at path under the users into out, and reports whether there
// is anything.
func (p *People) get(ctx context.Context, path string, out any) (bool, error) {
	token, err := p.tokens.Token(ctx)
	if err != nil {
		return false, err
	}
	found, refused, err := p.fetch(ctx, path, token, out)
	if !refused {
		return found, err
	}
	// A token Pocket ID no longer accepts is replaced once.
	p.tokens.Forget(token)
	token, err = p.tokens.Token(ctx)
	if err != nil {
		return false, err
	}
	found, _, err = p.fetch(ctx, path, token, out)
	return found, err
}

// fetch reads what is at path under the users into out, and reports whether
// there is anything and whether Pocket ID refused the token.
func (p *People) fetch(
	ctx context.Context, path, token string, out any,
) (bool, bool, error) {
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, p.address+"/api/admin/users"+path, nil,
	)
	if err != nil {
		return false, false, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := p.client.Do(req)
	if err != nil {
		return false, false, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return false, false, nil
	}
	if res.StatusCode == http.StatusUnauthorized {
		return false, true, fmt.Errorf("pocket id answered %d", res.StatusCode)
	}
	if res.StatusCode != http.StatusOK {
		return false, false, fmt.Errorf("pocket id answered %d", res.StatusCode)
	}
	return true, false, json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(out)
}
