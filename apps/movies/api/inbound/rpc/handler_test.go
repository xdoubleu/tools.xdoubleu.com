package rpc_test

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	moviesconnect "tools.xdoubleu.com/apps/movies/api/inbound/rpc"
	moviesdb "tools.xdoubleu.com/apps/movies/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/movies/api/internal/services"
	moviesv1 "tools.xdoubleu.com/gen/movies/v1"
	"tools.xdoubleu.com/kit/api/constants"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
)

func TestHandler_GetStatsErrors(t *testing.T) {
	svc := services.New(
		moviesdb.New(
			testDB,
		).Movies,
		sharedmocks.NewMockedAuthService(userID),
		nil,
		testFamily,
	)
	h := moviesconnect.NewHandler(svc.Movies)
	req := &moviesv1.GetStatsRequest{}

	_, err := h.GetStats(context.Background(), req)
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))

	//nolint:exhaustruct // only the ID matters
	user := shareddomain.User{ID: userID}
	ctx, cancel := context.WithCancel(
		context.WithValue(context.Background(), constants.UserContextKey, user),
	)
	cancel()
	_, err = h.GetStats(ctx, req)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
}
