package home_test

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	homev1 "tools.xdoubleu.com/gen/home/v1"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/logging"
	sharedmodels "tools.xdoubleu.com/internal/models"
	"tools.xdoubleu.com/internal/platform/home"
)

func TestGetToday_RequiresAUserInContext(t *testing.T) {
	h := home.NewHandler(home.NewService(logging.NewNopLogger(), home.Sources{
		Reading:   nil,
		Feeds:     nil,
		Meals:     nil,
		Shopping:  nil,
		Watching:  nil,
		Learning:  nil,
		Attention: nil,
	}))

	_, err := h.GetToday(t.Context(), &homev1.GetTodayRequest{})

	var connectErr *connect.Error
	require.ErrorAs(t, err, &connectErr)
	assert.Equal(t, connect.CodeUnauthenticated, connectErr.Code())
}

func TestGetToday_ReturnsTheUsersBlocks(t *testing.T) {
	src := &fakeSource{err: nil, gotLimit: 0}
	h := home.NewHandler(home.NewService(logging.NewNopLogger(), allSources(src)))
	user := adminUser()
	ctx := context.WithValue(t.Context(), constants.UserContextKey, *user)

	got, err := h.GetToday(ctx, &homev1.GetTodayRequest{})

	require.NoError(t, err)
	require.NotNil(t, got.Reading)
	assert.Equal(t, "Dune", got.Reading.Books[0].Title)
	require.NotNil(t, got.Shopping)
	assert.Equal(t, int32(4), got.Shopping.ItemCount)
}

func TestGetToday_FiltersBlocksByAccess(t *testing.T) {
	src := &fakeSource{err: nil, gotLimit: 0}
	h := home.NewHandler(home.NewService(logging.NewNopLogger(), allSources(src)))
	user := adminUser()
	user.Role, user.AppAccess = sharedmodels.RoleUser, []string{"movies"}
	ctx := context.WithValue(t.Context(), constants.UserContextKey, *user)

	got, err := h.GetToday(ctx, &homev1.GetTodayRequest{})

	require.NoError(t, err)
	assert.NotNil(t, got.Watching)
	assert.Nil(t, got.Reading)
	assert.Nil(t, got.Factory)
}
