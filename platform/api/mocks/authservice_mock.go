package mocks

import (
	"context"
	"net/http"

	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/domain"
)

const mockUserEmail = "user@example.com"

func NewMockedAuthService(userID string) auth.Service {
	return &MockedAuthService{
		userID:  userID,
		isAdmin: false,
		channel: "",
	}
}

// NewMockedAdminAuthService acts as an admin who also holds every grant.
func NewMockedAdminAuthService(userID string) auth.Service {
	return &MockedAuthService{
		userID:  userID,
		isAdmin: true,
		channel: "",
	}
}

// NewMockedChannelAuthService acts as a user authenticated through channel
// (a constants.Channel* value); the other constructors act as a browser.
func NewMockedChannelAuthService(
	userID string,
	isAdmin bool,
	channel string,
) auth.Service {
	return &MockedAuthService{userID: userID, isAdmin: isAdmin, channel: channel}
}

type MockedAuthService struct {
	userID  string
	isAdmin bool
	// channel is how requests authenticate; empty means a browser.
	channel string
}

// withUser puts the mock user and auth channel on the request context.
func (m *MockedAuthService) withUser(r *http.Request) context.Context {
	channel := m.channel
	if channel == "" {
		channel = constants.ChannelBrowser
	}
	ctx := context.WithValue(r.Context(), constants.AuthChannelContextKey, channel)
	return context.WithValue(ctx, constants.UserContextKey, m.mockUser())
}

func (m *MockedAuthService) mockUser() domain.User {
	role := domain.RoleUser
	apps := []string{"backlog", "watchparty", "recipes"}
	if m.isAdmin {
		role = domain.RoleAdmin
		apps = append(apps,
			"books", "feeds", "food", "games", "learningpaths", "movies", "polls",
			"taste", "todos", "trains", "factory", "books_admin", "factory_admin",
		)
	}
	return domain.User{
		ID:          m.userID,
		Email:       mockUserEmail,
		Role:        role,
		AppAccess:   apps,
		WriteAccess: apps,
		PrincipalID: "",
		HasMFA:      false,
		DisplayName: "",
	}
}

func (m *MockedAuthService) Access(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := m.withUser(r)
		next(w, r.WithContext(ctx))
	}
}

func (m *MockedAuthService) TemplateAccess(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := m.withUser(r)
		next(w, r.WithContext(ctx))
	}
}

func (m *MockedAuthService) ManageAccess(
	_ string, next http.HandlerFunc,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !m.isAdmin {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		ctx := m.withUser(r)
		next(w, r.WithContext(ctx))
	}
}

func (m *MockedAuthService) AppAccess(
	_ string,
	next http.HandlerFunc,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := m.withUser(r)
		next(w, r.WithContext(ctx))
	}
}

func (m *MockedAuthService) CanOpen(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

func (m *MockedAuthService) GetAllUsers(
	_ context.Context,
) ([]domain.User, error) {
	return []domain.User{m.mockUser()}, nil
}

func (m *MockedAuthService) SignOut(
	_ context.Context,
	_ string,
	_ bool,
) (*http.Cookie, *http.Cookie, error) {
	return nil, nil, nil
}

// LinkAccess answers CanOpen with Open and Err, and is Service for the rest.
type LinkAccess struct {
	auth.Service

	Open bool
	Err  error
}

func (l LinkAccess) CanOpen(context.Context, string, string) (bool, error) {
	return l.Open, l.Err
}
