package books_test

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	booksv1 "tools.xdoubleu.com/gen/books/v1"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

func setBookTag(
	t *testing.T,
	bookID, tag string,
	enabled bool,
) error {
	t.Helper()
	req := &booksv1.SetBookTagRequest{
		BookId: bookID, Tag: tag, Enabled: enabled,
	}
	_, err := newBooksTestClient(
		t,
	).SetBookTag(testhelper.WithCookie(context.Background(), accessToken.String()), req)
	return err
}

func bookTags(t *testing.T, book *domain.UserBook) []string {
	t.Helper()
	got, err := testApp.TestSeeds().Services.Books.GetUserBook(
		context.Background(), book.UserID, book.BookID,
	)
	require.NoError(t, err)
	return got.Tags
}

func TestConnectSetBookTag_RepeatIsIdempotent(t *testing.T) {
	book := addTestBook(t, "SetTagBook1")
	id := book.BookID.String()

	for range 2 {
		require.NoError(t, setBookTag(t, id, "poetry", true))
	}
	assert.Equal(t, 1, countTag(bookTags(t, book), "poetry"))

	for range 2 {
		require.NoError(t, setBookTag(t, id, "poetry", false))
	}
	assert.NotContains(t, bookTags(t, book), "poetry")
}

func TestConnectSetBookTag_KoboSync(t *testing.T) {
	book := addTestBook(t, "SetTagBook2")
	id := book.BookID.String()

	require.NoError(t, setBookTag(t, id, domain.TagKoboSync, true))
	assert.Contains(t, bookTags(t, book), domain.TagKoboSync)
	require.NoError(t, setBookTag(t, id, domain.TagKoboSync, false))
	assert.NotContains(t, bookTags(t, book), domain.TagKoboSync)
}

func TestConnectSetBookTag_InvalidRequests(t *testing.T) {
	book := addTestBook(t, "SetTagBook3")

	err := setBookTag(t, book.BookID.String(), "", true)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	err = setBookTag(t, "not-a-uuid", "poetry", true)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	err = setBookTag(t, "00000000-0000-0000-0000-000000000001", "poetry", true)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func countTag(tags []string, tag string) int {
	n := 0
	for _, t := range tags {
		if t == tag {
			n++
		}
	}
	return n
}

func TestConnectTagRPCs_RejectOwnBol(t *testing.T) {
	book := addTestBook(t, "SetTagBook3")
	id := book.BookID.String()
	client := newBooksTestClient(t)
	ctx := context.Background()

	err := setBookTag(t, id, domain.TagOwnBol, true)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	toggle := &booksv1.ToggleTagRequest{
		BookId: id, Tag: domain.TagOwnBol,
	}
	_, err = client.ToggleTag(testhelper.WithCookie(ctx, accessToken.String()), toggle)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	rename := &booksv1.RenameTagRequest{
		OldName: "poetry", NewName: domain.TagOwnBol,
	}
	_, err = client.RenameTag(testhelper.WithCookie(ctx, accessToken.String()), rename)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	del := &booksv1.DeleteTagRequest{Name: domain.TagOwnBol}
	_, err = client.DeleteTag(testhelper.WithCookie(ctx, accessToken.String()), del)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	assert.NotContains(t, bookTags(t, book), domain.TagOwnBol)
}
