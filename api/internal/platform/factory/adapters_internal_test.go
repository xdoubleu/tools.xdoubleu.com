package factory

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestManifestDigestReadsTheSecondField(t *testing.T) {
	body, status := "abc123 deadbeef\n", http.StatusOK
	handler := func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/downloads/"+jobImageManifest, r.URL.Path)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
	srv := httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(srv.Close)
	src := manifestDigest(srv.URL+"/", srv.Client())

	got, err := src(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "deadbeef", got)

	body = "garbage"
	_, err = src(t.Context())
	require.Error(t, err)

	body, status = "", http.StatusNotFound
	_, err = src(t.Context())
	require.Error(t, err)
}

type userForJobAccounts struct {
	JobAccounts
	user uuid.UUID
}

func (a userForJobAccounts) UserForJob(
	context.Context, uuid.UUID,
) (uuid.UUID, bool, error) {
	return a.user, true, nil
}

func TestAccountsPortPassesUserForJobThrough(t *testing.T) {
	user := uuid.New()
	port := adaptAccounts(userForJobAccounts{JobAccounts: nil, user: user})

	got, ok, err := port.UserForJob(t.Context(), uuid.New())

	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, user, got)
}
