package http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/access"
	booksclient "tools.xdoubleu.com/common/api/clients/books"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
)

func appRoutes(t *testing.T) http.Handler {
	t.Helper()
	app := appOf(sharedmocks.NewMockedAuthService("person"))
	mux := http.NewServeMux()
	app.RoutesForApps(gate.New(
		mux, logging.NewNopLogger(), app.SignIn(), access.Of("books"),
	))
	return mux
}

func TestAppsCanLookUpBooksForSomeone(t *testing.T) {
	server := httptest.NewServer(appRoutes(t))
	defer server.Close()
	client := booksclient.NewClient(server.URL, "key")
	book := uuid.New()

	_, err := client.GetLibraryBook(t.Context(), "person", book)
	require.ErrorIs(t, err, booksclient.ErrNotFound)

	_, err = client.EnsureLibraryBook(
		t.Context(),
		"person",
		"hardcover",
		"9780140447934",
		"to-read",
	)
	require.NoError(t, err)
	got, err := client.SearchLibrary(t.Context(), "person", "Odyssey")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "The Odyssey", got[0].Title)

	found, err := client.GetLibraryBook(t.Context(), "person", got[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "The Odyssey", found.Title)
}
