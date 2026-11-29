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
