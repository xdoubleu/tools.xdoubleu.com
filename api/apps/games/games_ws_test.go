package games_test

import (
	"context"
	"net/http"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"

	gamesv1 "tools.xdoubleu.com/gen/games/v1"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

func TestRefreshSteam(t *testing.T) {
	ctx, info := connect.NewClientContext(context.Background())
	info.RequestHeader().Set("Cookie", accessToken.String())

	_, err := newGamesTestClient(t).RefreshSteam(ctx, &gamesv1.RefreshSteamRequest{})
	assert.NoError(t, err)
}

// Other jobs aren't user-triggerable.
func TestRefreshOtherJob_NotFound(t *testing.T) {
	tReq := testhelper.CreateRequestTester(
		getRoutes(),
		http.MethodPost,
		"/"+testApp.GetName()+"/api/progress/books-storage-scan/refresh",
	)
	tReq.AddCookie(&accessToken)

	rs := tReq.Do(t)
	assert.Equal(t, http.StatusNotFound, rs.StatusCode)
}

func TestWebSocketProgress_Unauthenticated(t *testing.T) {
	tReq := testhelper.CreateRequestTester(
		getRoutes(),
		http.MethodGet,
		"/"+testApp.GetName()+"/api/progress",
	)

	rs := tReq.Do(t)
	// Auth middleware rejects before the upgrade is processed.
	assert.Equal(t, http.StatusUpgradeRequired, rs.StatusCode)
}
