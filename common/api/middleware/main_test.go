package middleware_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/kit/logging"
	"tools.xdoubleu.com/common/api/middleware"
)

func TestDefault(t *testing.T) {
	t.Parallel()

	handlers, err := middleware.Default(
		logging.NewNopLogger(),
		[]string{"http://localhost"},
	)
	require.NoError(t, err)
	assert.NotEmpty(t, handlers)
}

func TestMaxBodyBytes(t *testing.T) {
	var readErr error
	handler := middleware.MaxBodyBytes(4)(http.HandlerFunc(
		func(_ http.ResponseWriter, r *http.Request) {
			_, readErr = io.ReadAll(r.Body)
		},
	))

	handler.ServeHTTP(httptest.NewRecorder(),
		httptest.NewRequest(http.MethodPost, "/", strings.NewReader("12345")))
	require.Error(t, readErr)

	handler.ServeHTTP(httptest.NewRecorder(),
		httptest.NewRequest(http.MethodPost, "/", strings.NewReader("1234")))
	require.NoError(t, readErr)
}
