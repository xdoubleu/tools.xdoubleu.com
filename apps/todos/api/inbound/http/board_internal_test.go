package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBoardHookKeyChecksLengthAndValue(t *testing.T) {
	short := &Handler{boardHookKey: "short"} //nolint:exhaustruct // only the key
	assert.False(t, short.validBoardHookKey("short"))

	key := strings.Repeat("k", minBoardHookKeyLength)
	long := &Handler{boardHookKey: key} //nolint:exhaustruct // only the key
	assert.True(t, long.validBoardHookKey(key))
	assert.False(t, long.validBoardHookKey(key+"x"))
}

func TestBoardOwnerWithoutAVisitorIsRefused(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/projects", nil)
	req.Header.Set(BoardHeader, boardFactory)
	rec := httptest.NewRecorder()
	BoardOwner(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(
		rec, req,
	)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}
