package service

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/logging"
)

type askedApp struct{ testApp }

func (askedApp) RoutesForApps(r *gate.Router) {
	answer := func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "data")
	}
	r.SignedIn("an app that needs this one").HandleFunc("GET /data", answer)
	r.HandleFunc("GET /forgotten", answer)
	r.Users().HandleFunc("GET /for-visitors", answer)
}

func keysOf(name string, set map[string]string) (map[string]string, error) {
	return readAskerKeys(name, func(key string) string { return set[key] })
}

func TestOnlyAppsThatNeedItHaveAKey(t *testing.T) {
	keys, err := keysOf("family", map[string]string{
		"KEY_FROM_FOOD": testKey, "KEY_FROM_POLLS": testKey,
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"food": testKey}, keys)

	_, err = keysOf("family", map[string]string{"KEY_FROM_FOOD": "short"})
	require.ErrorIs(t, err, errWeakAskerKey)

	// It would be unclear which of the two asks.
	_, err = keysOf("family", map[string]string{
		"KEY_FROM_FOOD": testKey, "KEY_FROM_TASTE": testKey,
	})
	require.ErrorIs(t, err, errSameAskerKey)

	// Nothing needs Polls.
	keys, err = keysOf("polls", map[string]string{"KEY_FROM_FOOD": testKey})
	require.NoError(t, err)
	assert.Empty(t, keys)
}

func TestOnlyAnAppWithAKeyGetsAnAnswer(t *testing.T) {
	const auth = "Authorization"
	keys := map[string]string{
		"food": testKey, "taste": strings.Repeat("t", minKeyLength),
	}
	h := askersHandler("family", askedApp{testApp{}}, keys, logging.NewNopLogger())

	for name, header := range map[string][]string{
		"nothing":          nil,
		"empty key":        {auth, "Bearer "},
		"no scheme":        {auth, testKey},
		"wrong key":        {auth, "Bearer " + testKey + "x"},
		"part of a key":    {auth, "Bearer " + testKey[1:]},
		"the gateway's":    {KeyHeader, testKey},
		"a visitor's name": {userHeader, "u1", groupsHeader, "food"},
	} {
		res := send(h, http.MethodGet, "/data", header...)
		assert.Equal(t, http.StatusUnauthorized, res.StatusCode, name)
	}
	for _, key := range keys {
		res := send(h, http.MethodGet, "/data", auth, "Bearer "+key)
		assert.Equal(t, http.StatusOK, res.StatusCode)
	}
	// An app is no visitor, and a route that says nothing is for nobody.
	for _, path := range []string{"/forgotten", "/for-visitors"} {
		res := send(h, http.MethodGet, path, auth, "Bearer "+testKey)
		assert.Equal(t, http.StatusForbidden, res.StatusCode, path)
	}
}

func TestWithoutKeysNobodyGetsAnAnswer(t *testing.T) {
	h := askersHandler("family", askedApp{testApp{}}, nil, logging.NewNopLogger())
	for _, value := range []string{"", "Bearer ", "Bearer " + testKey} {
		res := send(h, http.MethodGet, "/data", "Authorization", value)
		assert.Equal(t, http.StatusUnauthorized, res.StatusCode, value)
	}
}
