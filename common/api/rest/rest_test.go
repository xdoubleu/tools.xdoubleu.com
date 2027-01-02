package rest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/rest"
)

var errOwn = errors.New("own")

type nobody struct{}

func (nobody) TemplateAccess(http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}
}

// serve adds one public address that fails with err, and one for admins.
func serve(err error) (*rest.API, http.Handler, *bytes.Buffer) {
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	known := rest.NewErrors(logger, rest.Status{Err: errOwn, Status: http.StatusConflict})
	fail := func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		return nil, known.Answer(ctx, err)
	}
	mux := http.NewServeMux()
	router := gate.New(mux, logger, nobody{}, access.Of("polls"))
	api := rest.New("Test")
	huma.Get(api.On(router.Public("a test")), "/open", fail)
	huma.Get(api.On(router), "/closed", fail)
	return api, mux, logs
}

func get(h http.Handler, path string) (int, string) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code, rec.Body.String()
}

func TestErrorsBecomeAnswers(t *testing.T) {
	for want, err := range map[int]error{
		http.StatusConflict: fmt.Errorf("wrapped: %w", errOwn),
		http.StatusNotFound: database.ErrResourceNotFound,
	} {
		_, mux, logs := serve(err)
		status, _ := get(mux, "/open")
		assert.Equal(t, want, status)
		assert.Empty(t, logs.String())
	}
}

func TestAnUnknownErrorIsLoggedAndNotTold(t *testing.T) {
	_, mux, logs := serve(errors.New("password in the database"))
	status, body := get(mux, "/open")
	assert.Equal(t, http.StatusInternalServerError, status)
	assert.NotContains(t, body, "password")
	assert.Contains(t, logs.String(), "password")
}

func TestRoutesStayBehindTheGateAndAreDescribed(t *testing.T) {
	api, mux, _ := serve(errOwn)
	status, _ := get(mux, "/closed")
	assert.Equal(t, http.StatusUnauthorized, status)

	described, err := api.Describe()
	require.NoError(t, err)
	assert.Contains(t, string(described), "/closed:")
	assert.Contains(t, string(described), "/open:")
	for _, path := range []string{"/openapi.json", "/docs", "/schemas/x"} {
		status, _ = get(mux, path)
		assert.Equal(t, http.StatusNotFound, status, path)
	}
}
