package mocks

import (
	"context"
	"net/http"

	"tools.xdoubleu.com/common/api/auth"
	"tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
)

const mockUserEmail = "user@example.com"

func NewMockedAuthService(userID string) auth.Service {
	return &MockedAuthService{
		userID:  userID,
		isAdmin: false,
		channel: "",
		apps:    mockApps(),
	}
}

// NewMockedAuthServiceWithApps signs in a user who has only these apps.
func NewMockedAuthServiceWithApps(userID string, apps ...string) auth.Service {
	return &MockedAuthService{
		userID:  userID,
		isAdmin: false,
		channel: "",
		apps:    apps,
	}
}

func NewMockedAdminAuthService(userID string) auth.Service {
	return &MockedAuthService{
		userID:  userID,
		isAdmin: true,
		channel: "",
		apps:    mockApps(),
	}
}

// NewMockedChannelAuthService acts as a user authenticated through channel
// (a constants.Channel* value); the other constructors act as a browser.
func NewMockedChannelAuthService(
	userID string,
	isAdmin bool,
	channel string,
) auth.Service {
	return &MockedAuthService{
		userID: userID, isAdmin: isAdmin, channel: channel, apps: mockApps(),
	}
}

type MockedAuthService struct {
	userID  string
	isAdmin bool
	// channel is how requests authenticate; empty means a browser.
	channel string
	apps    []string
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

// mockApps is every app, so a test only has to choose between user and admin.
func mockApps() []string {
	return []string{
		"books", "feeds", "food", "games", "learningpaths", "movies",
		"polls", "taste", "todos", "trains",
	}
}

func (m *MockedAuthService) mockUser() domain.User {
	role := domain.RoleUser
	if m.isAdmin {
		role = domain.RoleAdmin
	}
	return domain.User{
		ID:          m.userID,
		Email:       mockUserEmail,
		Role:        role,
		Groups:      m.apps,
		AppAccess:   m.apps,
		WriteAccess: m.apps,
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

func (m *MockedAuthService) AdminAccess(next http.HandlerFunc) http.HandlerFunc {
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
