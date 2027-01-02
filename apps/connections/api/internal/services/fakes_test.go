//nolint:exhaustruct // test fakes use zero values
package services_test

import (
	"context"
	"log/slog"
	"net/url"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/apps/connections/api/internal/services"
)

type fakeStore struct {
	accounts     map[domain.Key]domain.Account
	statuses     map[string][]domain.Status
	keys         []domain.Key
	calls        []string
	removed      []domain.Key
	saved        []domain.Key
	listErr      error
	getErr       error
	saveErr      error
	renewErr     error
	removeErr    error
	personalErr  error
	renewed      domain.Key
	renewInvoked bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		accounts: map[domain.Key]domain.Account{},
		statuses: map[string][]domain.Status{},
		keys:     nil, calls: nil, removed: nil, saved: nil,
		listErr: nil, getErr: nil, saveErr: nil, renewErr: nil,
		removeErr: nil, personalErr: nil, renewed: domain.Key{},
		renewInvoked: false,
	}
}

var _ services.Store = (*fakeStore)(nil)

func (s *fakeStore) Get(
	_ context.Context, key domain.Key,
) (domain.Account, error) {
	s.calls = append(s.calls, "Get")
	if s.getErr != nil {
		return domain.Account{}, s.getErr
	}
	account, ok := s.accounts[key]
	if !ok {
		return domain.Account{}, domain.ErrNotConnected
	}
	return account, nil
}

func (s *fakeStore) Save(
	_ context.Context, key domain.Key, account domain.Account, _ string,
) error {
	s.calls = append(s.calls, "Save")
	if s.saveErr != nil {
		return s.saveErr
	}
	s.accounts[key] = account
	s.saved = append(s.saved, key)
	return nil
}

func (s *fakeStore) Renew(
	ctx context.Context, key domain.Key,
	renew func(context.Context, *oauth2.Token) (*oauth2.Token, error),
) (*oauth2.Token, error) {
	s.calls = append(s.calls, "Renew")
	s.renewed = key
	s.renewInvoked = true
	if s.renewErr != nil {
		return nil, s.renewErr
	}
	account := s.accounts[key]
	token, err := renew(ctx, account.Token)
	if err != nil {
		return nil, err
	}
	account.Token = token
	s.accounts[key] = account
	return token, nil
}

func (s *fakeStore) Remove(
	_ context.Context, key domain.Key,
) (*oauth2.Token, error) {
	s.calls = append(s.calls, "Remove")
	if s.removeErr != nil {
		return nil, s.removeErr
	}
	s.removed = append(s.removed, key)
	account, ok := s.accounts[key]
	delete(s.accounts, key)
	if !ok {
		return nil, nil //nolint:nilnil // nothing stored to cancel
	}
	return account.Token, nil
}

func (s *fakeStore) List(
	_ context.Context, person string,
) ([]domain.Status, error) {
	s.calls = append(s.calls, "List")
	return s.statuses[person], s.listErr
}

func (s *fakeStore) Personal(_ context.Context) ([]domain.Key, error) {
	s.calls = append(s.calls, "Personal")
	return s.keys, s.personalErr
}

type fakeSite struct {
	mu         sync.Mutex
	scopes     []string
	state      string
	answer     url.Values
	finish     *oauth2.Token
	finishErr  error
	renewed    *oauth2.Token
	renewToken *oauth2.Token
	renewErr   error
	cancelled  *oauth2.Token
	cancelErr  error
}

var _ services.Site = (*fakeSite)(nil)

func (s *fakeSite) SignIn(state string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = state
	return "https://site.example/sign-in?state=" + state
}

func (s *fakeSite) Finish(
	_ context.Context, state string, answer url.Values,
) (*oauth2.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state, s.answer = state, answer
	if s.finishErr != nil {
		return nil, s.finishErr
	}
	return s.finish, nil
}

func (s *fakeSite) Renew(
	_ context.Context, old *oauth2.Token,
) (*oauth2.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.renewed = old
	if s.renewErr != nil {
		return nil, s.renewErr
	}
	return s.renewToken, nil
}

func (s *fakeSite) Cancel(
	_ context.Context, token *oauth2.Token,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancelled = token
	return s.cancelErr
}

func (s *fakeSite) Scopes() []string { return s.scopes }

type fakePeople struct {
	people     map[string]domain.Person
	byEmail    map[string]domain.Person
	err        error
	byEmailErr error
}

func newFakePeople() *fakePeople {
	return &fakePeople{
		people: map[string]domain.Person{}, byEmail: map[string]domain.Person{},
		err: nil, byEmailErr: nil,
	}
}

func (p *fakePeople) Person(
	_ context.Context, id string,
) (domain.Person, error) {
	if p.err != nil {
		return domain.Person{}, p.err
	}
	return p.people[id], nil
}

func (p *fakePeople) ByEmail(
	_ context.Context, email string,
) (domain.Person, error) {
	if p.byEmailErr != nil {
		return domain.Person{}, p.byEmailErr
	}
	return p.byEmail[email], nil
}

type fakeMailer struct {
	sent []sentMessage
	err  error
}

type sentMessage struct {
	to, subject, body string
	deadline          time.Time
}

func (m *fakeMailer) SendTo(
	ctx context.Context, to, subject, body string,
) error {
	deadline, _ := ctx.Deadline()
	m.sent = append(m.sent, sentMessage{
		to: to, subject: subject, body: body, deadline: deadline,
	})
	return m.err
}

func testLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }
