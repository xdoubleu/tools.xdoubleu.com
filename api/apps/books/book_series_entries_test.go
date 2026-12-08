package books_test

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/internal/models"
	booksv1 "tools.xdoubleu.com/gen/books/v1"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

func findSeries(resp *booksv1.ListSeriesResponse, name string) *booksv1.SeriesSummary {
	for _, s := range resp.Series {
		if s.Name == name {
			return s
		}
	}
	return nil
}

func TestSeriesEntries_Lifecycle(t *testing.T) {
	ctx := testhelper.WithCookie(context.Background(), accessToken.String())
	client := newBooksTestClient(t)
	name := "Entry Saga " + uuid.NewString()[:8]

	_, err := client.UndoDropSeries(ctx, &booksv1.UndoDropSeriesRequest{Name: name})
	var connErr *connect.Error
	require.ErrorAs(t, err, &connErr)
	assert.Equal(t, connect.CodeNotFound, connErr.Code())

	_, err = client.AddSeries(ctx, &booksv1.AddSeriesRequest{Name: name})
	require.NoError(t, err)
	list, err := client.ListSeries(ctx, &booksv1.ListSeriesRequest{})
	require.NoError(t, err)
	got := findSeries(list, name)
	require.NotNil(t, got)
	assert.Equal(t, booksv1.SeriesState_SERIES_STATE_WANTED, got.State)
	require.NotNil(t, got.Next, "the mock's volume 1 is next")
	assert.False(t, got.Next.Owned)

	_, err = client.DropSeries(ctx, &booksv1.DropSeriesRequest{Name: name})
	require.NoError(t, err)
	list, err = client.ListSeries(ctx, &booksv1.ListSeriesRequest{})
	require.NoError(t, err)
	assert.Equal(t, booksv1.SeriesState_SERIES_STATE_DROPPED,
		findSeries(list, name).State)

	_, err = client.UndoDropSeries(ctx, &booksv1.UndoDropSeriesRequest{Name: name})
	require.NoError(t, err)
	list, err = client.ListSeries(ctx, &booksv1.ListSeriesRequest{})
	require.NoError(t, err)
	assert.Equal(t, booksv1.SeriesState_SERIES_STATE_WANTED,
		findSeries(list, name).State)
}

func TestSeriesEntries_StartedWithoutEntry(t *testing.T) {
	ctx := testhelper.WithCookie(context.Background(), accessToken.String())
	client := newBooksTestClient(t)
	name := "Started Saga " + uuid.NewString()[:8]

	ub := addBookInSeries(t, "Started "+name, name, f64(2))
	ub.Status = models.StatusRead
	require.NoError(t, testApp.TestSeeds().Services.Books.UpdateStatus(
		context.Background(), userID, *ub,
	))

	list, err := client.ListSeries(ctx, &booksv1.ListSeriesRequest{})
	require.NoError(t, err)
	got := findSeries(list, name)
	require.NotNil(t, got)
	assert.Equal(t, booksv1.SeriesState_SERIES_STATE_IN_PROGRESS, got.State)

	_, err = client.DropSeries(ctx, &booksv1.DropSeriesRequest{Name: name})
	require.NoError(t, err)
	reloaded, err := testApp.TestSeeds().Repositories.Books.GetUserBook(
		context.Background(), userID, ub.BookID,
	)
	require.NoError(t, err)
	assert.Equal(t, models.StatusRead, reloaded.Status, "drop leaves book statuses")
}

func TestSeriesEntries_EmptyName_InvalidArgument(t *testing.T) {
	ctx := testhelper.WithCookie(context.Background(), accessToken.String())
	client := newBooksTestClient(t)

	for _, call := range []func() error{
		func() error {
			_, err := client.AddSeries(ctx, &booksv1.AddSeriesRequest{Name: " "})
			return err
		},
		func() error {
			_, err := client.DropSeries(ctx, &booksv1.DropSeriesRequest{Name: " "})
			return err
		},
		func() error {
			_, err := client.UndoDropSeries(ctx, &booksv1.UndoDropSeriesRequest{Name: " "})
			return err
		},
	} {
		var connErr *connect.Error
		require.ErrorAs(t, call(), &connErr)
		assert.Equal(t, connect.CodeInvalidArgument, connErr.Code())
	}
}

func TestBuildSharedSeries_OnlyInProgress(t *testing.T) {
	ctx := testhelper.WithCookie(context.Background(), accessToken.String())
	client := newBooksTestClient(t)
	wanted := "Wanted Saga " + uuid.NewString()[:8]
	dropped := "Dropped Saga " + uuid.NewString()[:8]
	for _, name := range []string{wanted, dropped} {
		_, err := client.AddSeries(ctx, &booksv1.AddSeriesRequest{Name: name})
		require.NoError(t, err)
	}
	_, err := client.DropSeries(ctx, &booksv1.DropSeriesRequest{Name: dropped})
	require.NoError(t, err)

	started := "Started Saga " + uuid.NewString()[:8]
	first := addBookInSeries(t, "Started One "+started, started, f64(1))
	first.Status = models.StatusRead
	require.NoError(t, testApp.TestSeeds().Services.Books.UpdateStatus(
		context.Background(), userID, *first,
	))
	addBookInSeries(t, "Started Two "+started, started, f64(2))

	shared, err := testApp.BuildSharedSeries(context.Background(), userID)
	require.NoError(t, err)
	var names []string
	for _, s := range shared {
		names = append(names, s.Name)
	}
	assert.Contains(t, names, started)
	for _, s := range shared {
		assert.Equal(t, booksv1.SeriesState_SERIES_STATE_IN_PROGRESS, s.State)
		assert.NotEqual(t, wanted, s.Name)
		assert.NotEqual(t, dropped, s.Name)
	}
}

func TestSeriesEntries_NotASeries(t *testing.T) {
	ctx := testhelper.WithCookie(context.Background(), accessToken.String())
	client := newBooksTestClient(t)
	name := "Line " + uuid.NewString()[:8]

	first := addBookInSeries(t, "Line One "+name, name, f64(1))
	first.Status = models.StatusRead
	require.NoError(t, testApp.TestSeeds().Services.Books.UpdateStatus(
		context.Background(), userID, *first,
	))

	_, err := client.SetSeriesNotASeries(
		ctx, &booksv1.SetSeriesNotASeriesRequest{Name: name, NotASeries: true},
	)
	require.NoError(t, err)

	list, err := client.ListSeries(ctx, &booksv1.ListSeriesRequest{})
	require.NoError(t, err)
	got := findSeries(list, name)
	require.NotNil(t, got)
	assert.Equal(t, booksv1.SeriesState_SERIES_STATE_NOT_A_SERIES, got.State)
	assert.Nil(t, got.Next)

	series, err := client.GetSeries(ctx, &booksv1.GetSeriesRequest{Name: name})
	require.NoError(t, err)
	assert.True(t, series.NotASeries)
	assert.NotEmpty(t, series.Entries)

	shared, err := testApp.BuildSharedSeries(context.Background(), userID)
	require.NoError(t, err)
	for _, s := range shared {
		assert.NotEqual(t, name, s.Name)
	}

	_, err = client.SetSeriesNotASeries(
		ctx, &booksv1.SetSeriesNotASeriesRequest{Name: name, NotASeries: false},
	)
	require.NoError(t, err)
	list, err = client.ListSeries(ctx, &booksv1.ListSeriesRequest{})
	require.NoError(t, err)
	assert.Equal(t, booksv1.SeriesState_SERIES_STATE_FINISHED,
		findSeries(list, name).State, "derived from the books again")
	series, err = client.GetSeries(ctx, &booksv1.GetSeriesRequest{Name: name})
	require.NoError(t, err)
	assert.False(t, series.NotASeries)

	_, err = client.SetSeriesNotASeries(
		ctx, &booksv1.SetSeriesNotASeriesRequest{Name: name, NotASeries: false},
	)
	var connErr *connect.Error
	require.ErrorAs(t, err, &connErr)
	assert.Equal(t, connect.CodeNotFound, connErr.Code())
}
