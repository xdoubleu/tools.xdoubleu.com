package books_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	books "tools.xdoubleu.com/apps/books/api"
	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/logging"
	"tools.xdoubleu.com/common/api/service"
)

// askAlone sends one request to Books as apps/books/api/cmd runs it.
func askAlone(t *testing.T, path, groups string) int {
	t.Helper()
	app := books.NewStandalone(t.Context(), logging.NewNopLogger(), testDB,
		books.Settings{
			R2Endpoint: "", R2AccessKeyID: "", R2SecretKey: "", R2Bucket: "",
			HardcoverAPIKey: "",
		})
	mux := http.NewServeMux()
	app.Routes("books",
		gate.New(mux, app.Logger, service.Visitor{}, access.Of("books")))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	req.Header.Set("X-User-Id", userID)
	req.Header.Set("X-User-Groups", groups)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec.Code
}

func TestStandaloneIsForItsUsers(t *testing.T) {
	assert.Equal(t, http.StatusForbidden, askAlone(t, "/books/library", "feeds"))
	assert.Equal(t, http.StatusOK, askAlone(t, "/books/library", "books"))
}

// A Kobo has no account: the secret in its address is the way in.
func TestStandaloneSyncsKobos(t *testing.T) {
	path := books.Standalone{Books: nil}.DirectPath()
	assert.Equal(t, http.StatusForbidden,
		askAlone(t, path+"wrong/v1/initialization", ""), "not over https")
}

func TestStandaloneCatalogueIsForItsAdmins(t *testing.T) {
	for _, path := range []string{"/books/catalog/duplicates", "/books/catalog/scan"} {
		assert.Equal(t, http.StatusForbidden, askAlone(t, path, "books"))
		assert.Equal(t, http.StatusOK, askAlone(t, path, "books,books_admin"))
	}
}
