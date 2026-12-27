package games_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/games/api/inbound/jobs"
	"tools.xdoubleu.com/kit/api/logging"
	internalmodels "tools.xdoubleu.com/platform/api/domain"
)

type noUsersAuthService struct{}

func (m *noUsersAuthService) Access(next http.HandlerFunc) http.HandlerFunc {
	return next
}

func (m *noUsersAuthService) TemplateAccess(next http.HandlerFunc) http.HandlerFunc {
	return next
}

func (m *noUsersAuthService) ManageAccess(
	_ string, next http.HandlerFunc,
) http.HandlerFunc {
	return next
}

func (m *noUsersAuthService) AppAccess(
	_ string,
	next http.HandlerFunc,
) http.HandlerFunc {
	return next
}

func (m *noUsersAuthService) CanOpen(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}

func (m *noUsersAuthService) GetAllUsers(
	_ context.Context,
) ([]internalmodels.User, error) {
	return []internalmodels.User{}, nil
}

func (m *noUsersAuthService) SignOut(
	_ context.Context,
	_ string,
	_ bool,
) (*http.Cookie, *http.Cookie, error) {
	return nil, nil, nil
}

func TestSteamJobNoUsers(t *testing.T) {
	job := jobs.NewSteamJob(
		&noUsersAuthService{},
		testApp.TestSeeds().Services.Steam,
	)
	err := job.Run(context.Background(), logging.NewNopLogger())
	assert.Nil(t, err)
}

func TestSteamJob(t *testing.T) {
	job := jobs.NewSteamJob(
		testApp.TestSeeds().Services.Auth,
		testApp.TestSeeds().Services.Steam,
	)
	assert.NotEmpty(t, job.ID())
	assert.NotZero(t, job.RunEvery())

	err := job.Run(context.Background(), logging.NewNopLogger())
	assert.Nil(t, err)
}
