package rpc_test

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gamesconnect "tools.xdoubleu.com/apps/games/api/inbound/rpc"
	gamesv1 "tools.xdoubleu.com/gen/games/v1"
)

func TestSetGameCoOp_Unauthenticated(t *testing.T) {
	h := &gamesconnect.Handler{}
	_, err := h.SetGameCoOp(
		context.Background(),
		&gamesv1.SetGameCoOpRequest{GameId: 1, CoOp: true},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestGetSeries_Unauthenticated(t *testing.T) {
	h := &gamesconnect.Handler{}
	_, err := h.GetSeries(context.Background(), &gamesv1.GetSeriesRequest{})
	require.Error(t, err)
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestGetWikidataGaps_Unauthenticated(t *testing.T) {
	h := &gamesconnect.Handler{}
	_, err := h.GetWikidataGaps(
		context.Background(),
		&gamesv1.GetWikidataGapsRequest{},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}
