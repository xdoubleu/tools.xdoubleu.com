package taste_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	taste "tools.xdoubleu.com/apps/taste/api"
	"tools.xdoubleu.com/apps/taste/api/internal/tastetest"
	tastev1 "tools.xdoubleu.com/gen/taste/v1"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/consumption"
	"tools.xdoubleu.com/platform/api/jobqueue"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/push"
)

func TestMain(m *testing.M) {
	tastetest.Setup()
	if err := jobqueue.CreateTable(context.Background(), tastetest.DB); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestAppMetadata(t *testing.T) {
	a := taste.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(
			tastetest.UserID,
		),
		logging.NewNopLogger(),
		tastetest.Cfg,
		tastetest.DB,
		tastetest.Family,
		nil,
		tastetest.NoCatalogs(),
	)
	assert.Equal(t, "taste", a.GetName())
	assert.Equal(t, "Taste", a.GetDisplayName())
	require.NoError(t, a.Start())
}

func TestNewUsesTheProcessPushService(t *testing.T) {
	sctx := push.WithService(context.Background(),
		push.NewService(nil, nil, "", logging.NewNopLogger()))
	a := taste.New(
		sctx,
		sharedmocks.NewMockedAuthService(tastetest.UserID),
		logging.NewNopLogger(),
		tastetest.Cfg,
		tastetest.DB,
		tastetest.Family,
		nil,
		tastetest.NoCatalogs(),
	)
	assert.Equal(t, "taste", a.GetName())
}

func TestGetStats(t *testing.T) {
	c := tastetest.NewClient(
		t,
		tastetest.UserSource{
			Name:   "books",
			Events: []consumption.Event{tastetest.Book},
			Err:    nil,
		},
		tastetest.UserSource{
			Name:   "games",
			Events: []consumption.Event{tastetest.Game},
			Err:    nil,
		},
	)
	resp, err := c.GetStats(context.Background(), &tastev1.GetStatsRequest{})
	require.NoError(t, err)

	require.Len(t, resp.Domains, 6)
	books := resp.Domains[0]
	assert.Equal(t, "books", books.Domain)
	assert.Equal(t, int32(1), books.Consumed)
	assert.Equal(t, int32(1), books.Positive)
	assert.Equal(t, "2026-03-04T05:06:07Z", books.LastAt)
	games := resp.Domains[2]
	assert.Equal(t, int32(1), games.Negative)
	assert.Empty(t, games.LastAt)

	assert.Len(t, resp.Months, 12)
	require.Len(t, resp.TopTags, 1)
	assert.Equal(t, "sci-fi", resp.TopTags[0].Name)
	assert.Equal(t, []string{"books"}, resp.TopTags[0].Domains)
	require.Len(t, resp.TopCreators, 1)
	assert.Equal(t, "Frank Herbert", resp.TopCreators[0].Name)
}

func TestGetStats_MonthCounts(t *testing.T) {
	recent := tastetest.Book
	recent.At = time.Now()
	c := tastetest.NewClient(
		t,
		tastetest.UserSource{
			Name:   "books",
			Events: []consumption.Event{recent},
			Err:    nil,
		},
	)
	resp, err := c.GetStats(context.Background(), &tastev1.GetStatsRequest{})
	require.NoError(t, err)
	last := resp.Months[11]
	require.Len(t, last.Counts, 1)
	assert.Equal(t, "books", last.Counts[0].Domain)
	assert.Equal(t, int32(1), last.Counts[0].Count)
	assert.Empty(t, resp.Months[0].Counts)
}

func TestListEvents(t *testing.T) {
	c := tastetest.NewClient(
		t,
		tastetest.UserSource{
			Name:   "books",
			Events: []consumption.Event{tastetest.Game, tastetest.Book},
			Err:    nil,
		},
	)
	resp, err := c.ListEvents(
		context.Background(),
		&tastev1.ListEventsRequest{Domain: "", Limit: 1, Offset: 0},
	)
	require.NoError(t, err)
	require.Len(t, resp.Events, 1)
	assert.True(t, resp.HasMore)
	e := resp.Events[0]
	assert.Equal(t, "Dune", e.Title)
	assert.Equal(t, "books", e.Domain)
	assert.Equal(t, "b1", e.ItemId)
	assert.Equal(t, "Frank Herbert", e.Creator)
	assert.Equal(t, []string{"sci-fi"}, e.Tags)
	assert.Equal(t, "2026-03-04T05:06:07Z", e.At)
	assert.Equal(t, int32(2), e.Signal)
	assert.Equal(t, "rated 5★", e.Reason)

	resp, err = c.ListEvents(
		context.Background(),
		&tastev1.ListEventsRequest{Domain: "", Limit: 1, Offset: 1},
	)
	require.NoError(t, err)
	require.Len(t, resp.Events, 1)
	assert.Equal(t, "Outer Wilds", resp.Events[0].Title)
	assert.Empty(t, resp.Events[0].At)
	assert.Equal(t, int32(-1), resp.Events[0].Signal)
	assert.False(t, resp.HasMore)

	resp, err = c.ListEvents(
		context.Background(),
		&tastev1.ListEventsRequest{Domain: "games", Limit: 0, Offset: 0},
	)
	require.NoError(t, err)
	require.Len(t, resp.Events, 1)
	assert.Equal(t, "Outer Wilds", resp.Events[0].Title)

	resp, err = c.ListEvents(
		context.Background(),
		&tastev1.ListEventsRequest{Domain: "", Limit: 0, Offset: 10},
	)
	require.NoError(t, err)
	assert.Empty(t, resp.Events)
	assert.False(t, resp.HasMore)
}

func TestListEvents_InvalidArguments(t *testing.T) {
	c := tastetest.NewClient(t)
	for _, req := range []*tastev1.ListEventsRequest{
		{Domain: "music", Limit: 0, Offset: 0},
		{Domain: "", Limit: 0, Offset: -1},
	} {
		_, err := c.ListEvents(context.Background(), req)
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	}
}

func TestSourceErrorIsInternal(t *testing.T) {
	c := tastetest.NewClient(
		t,
		tastetest.UserSource{Name: "books", Events: nil, Err: errors.New("db down")},
	)
	_, err := c.GetStats(context.Background(), &tastev1.GetStatsRequest{})
	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	_, err = c.ListEvents(
		context.Background(),
		&tastev1.ListEventsRequest{Domain: "", Limit: 0, Offset: 0},
	)
	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
}

// TestSourcesNeedAppAccess: a user sees only the apps they may open; the
// mocked user has recipes access but not books.
func TestSourcesNeedAppAccess(t *testing.T) {
	c := tastetest.NewClientAs(
		t,
		sharedmocks.NewMockedAuthServiceWithApps(tastetest.UserID, "taste", "recipes"),
		tastetest.UserSource{
			Name:   "books",
			Events: []consumption.Event{tastetest.Book},
			Err:    nil,
		},
		tastetest.UserSource{
			Name:   "recipes",
			Events: []consumption.Event{tastetest.Game},
			Err:    nil,
		},
		tastetest.UserSource{
			Name:   "feeds",
			Events: nil,
			Err:    errors.New("never called"),
		},
	)
	resp, err := c.ListEvents(
		context.Background(),
		&tastev1.ListEventsRequest{Domain: "", Limit: 0, Offset: 0},
	)
	require.NoError(t, err)
	require.Len(t, resp.Events, 1)
	assert.Equal(t, "Outer Wilds", resp.Events[0].Title)
}

func TestNew_WarnsOnlyWithoutKey(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	taste.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(tastetest.UserID),
		logger,
		tastetest.Cfg,
		tastetest.DB,
		tastetest.Family,
		nil,
		tastetest.NoCatalogs(),
	)
	assert.Contains(t, logs.String(), "TASTE_OPENROUTER_API_KEY not set")

	logs.Reset()
	cfg := tastetest.Cfg
	cfg.OpenRouterAPIKey = "key"
	taste.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(tastetest.UserID),
		logger,
		cfg,
		tastetest.DB,
		tastetest.Family,
		nil,
		tastetest.NoCatalogs(),
	)
	assert.Empty(t, logs.String())
}

// sharedSource is app name's fixed events for family subjects only.
type sharedSource struct {
	name   string
	events []consumption.Event
}

func (s sharedSource) GetName() string { return s.name }

func (s sharedSource) ListConsumption(
	_ context.Context, uid string,
) ([]consumption.Event, error) {
	if !consumption.IsSharedSubject(uid) {
		return nil, nil
	}
	return s.events, nil
}

func TestGetStats_SharedReadsOnlyTheSharedMoviesList(t *testing.T) {
	movie := consumption.Event{
		Domain: consumption.DomainMovies, ItemID: "movie:603", Title: "The Matrix",
		Creator: "", Tags: []string{"sci-fi"}, At: tastetest.Read,
		Signal: consumption.Positive, Reason: "watched",
	}
	c := tastetest.NewClient(
		t,
		sharedSource{name: "movies", events: []consumption.Event{movie}},
		sharedSource{name: "books", events: []consumption.Event{tastetest.Book}},
		tastetest.UserSource{
			Name:   "games",
			Events: []consumption.Event{tastetest.Game},
			Err:    nil,
		},
	)
	ctx := context.Background()

	shared, err := c.ListEvents(ctx, &tastev1.ListEventsRequest{Shared: true})
	require.NoError(t, err)
	require.Len(t, shared.Events, 1, "only movies feed the shared taste")
	assert.Equal(t, "The Matrix", shared.Events[0].Title)

	solo, err := c.ListEvents(ctx, &tastev1.ListEventsRequest{})
	require.NoError(t, err)
	require.Len(t, solo.Events, 1, "shared watches never feed the solo taste")
	assert.Equal(t, "Outer Wilds", solo.Events[0].Title)
}
