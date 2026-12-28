package http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	families "tools.xdoubleu.com/platform/api/family"
)

// What other apps ask with has to understand what Family answers.
func TestTheClientOfOtherAppsUnderstandsFamily(t *testing.T) {
	mux := http.NewServeMux()
	testApp.RoutesForApps(router(mux, food{}))
	server := httptest.NewServer(mux)
	defer server.Close()
	client := families.NewClient(server.URL, "the key")
	me, partner := someone(), someone()

	people, err := client.People(t.Context(), me.id)
	require.NoError(t, err)
	assert.Equal(t, []string{me.id}, people)

	partner.joins(t, me)
	people, err = client.People(t.Context(), me.id)
	require.NoError(t, err)
	assert.Equal(t, []string{me.id, partner.id}, people)
	mine, err := client.EnsureFamily(t.Context(), me.id)
	require.NoError(t, err)
	theirs, err := client.EnsureFamily(t.Context(), partner.id)
	require.NoError(t, err)
	assert.Equal(t, mine, theirs)

	partner.does(t, http.MethodDelete, "/family/me")
	people, err = client.People(t.Context(), me.id)
	require.NoError(t, err)
	assert.Equal(t, []string{me.id}, people)
}
