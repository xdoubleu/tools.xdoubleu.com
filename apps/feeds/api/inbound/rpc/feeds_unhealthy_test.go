package rpc_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	feeds "tools.xdoubleu.com/apps/feeds/api"
	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
	"tools.xdoubleu.com/gen/feeds/v1/feedsv1connect"
	"tools.xdoubleu.com/internal/kit/testhelper"
	sharedmocks "tools.xdoubleu.com/internal/mocks"
	"tools.xdoubleu.com/internal/platform/mailer"
	"tools.xdoubleu.com/internal/platform/notifications"
)

// newAdminFeedsClient returns a client authenticated as an admin.
func newAdminFeedsClient(t *testing.T) feedsv1connect.FeedServiceClient {
	t.Helper()
	adminApp := feeds.NewInner(
		context.Background(),
		sharedmocks.NewMockedAdminAuthService(feedstest.UserID),
		feedstest.App.Logger,
		feedstest.App.Config,
		feedstest.DB,
		feedstest.MockWebFetch,
		notifications.New(
			context.Background(),
			feedstest.App.Logger,
			mailer.New("", "", ""),
		),
		feedstest.AppUsersRepo,
	)
	ts := httptest.NewServer(testhelper.BuildMux(adminApp))
	t.Cleanup(ts.Close)
	return feedsv1connect.NewFeedServiceClient(
		connect.NewClient(
			connecthttp.NewTransport(
				http.DefaultClient,
				ts.URL,
				connecthttp.WithReadMaxBytes(0),
			),
		),
	)
}

func TestGetUnhealthyFeeds_NonAdmin_PermissionDenied(t *testing.T) {
	client := feedstest.NewFeedsClient(t)

	_, err := client.GetUnhealthyFeeds(
		context.Background(),
		&feedsv1.GetUnhealthyFeedsRequest{},
	)
	require.Error(t, err)
	var connErr *connect.Error
	require.ErrorAs(t, err, &connErr)
	assert.Equal(t, connect.CodePermissionDenied, connErr.Code())
}

func TestGetUnhealthyFeeds_Admin_Success(t *testing.T) {
	client := newAdminFeedsClient(t)

	resp, err := client.GetUnhealthyFeeds(
		context.Background(),
		&feedsv1.GetUnhealthyFeedsRequest{},
	)
	require.NoError(t, err)
	assert.NotNil(t, resp)
}
