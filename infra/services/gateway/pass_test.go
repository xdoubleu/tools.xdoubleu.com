package gateway_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (s *stack) httpsClient(t *testing.T) *http.Client {
	t.Helper()
	return &http.Client{
		Timeout: startTimeout,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{RootCAs: s.certPool},
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				//nolint:exhaustruct // defaults are fine
				return (&net.Dialer{}).DialContext(ctx, network, s.gateway)
			},
		},
	}
}

// Pocket ID is passed through: it owns its sign-in, and gateway identity headers
// never reach it.
func (s *stack) testPocketIDPassThrough(t *testing.T) {
	t.Helper()
	visitor := s.visitor(t, http.Header{
		"Cf-Connecting-Ip": {"203.0.113.5"},
		"X-User-Id":        {"forged"},
		"X-Gateway-Key":    {"forged"},
	})
	got := visitor.get(t, idURL+"/authorize?client_id=tools")
	require.Equal(t, http.StatusOK, got.status, got.body)
	require.Equal(t, idURL+"/authorize?client_id=tools", got.url)
	var headers http.Header
	require.NoError(t, json.Unmarshal([]byte(got.body), &headers))
	assert.Equal(t, []string{"/authorize"}, headers["X-Echo-Path"])
	assert.Equal(t, []string{"id.xdoubleu.com"}, headers["X-Echo-Host"])
	assert.Equal(t, []string{"203.0.113.5"}, headers["Cf-Connecting-Ip"])
	assert.Equal(t, []string{"https"}, headers["X-Forwarded-Proto"])
	assert.Empty(t, headers["X-User-Id"])
	assert.Empty(t, headers["X-Gateway-Key"])
}

// Open WebUI keeps its own sign-in, large uploads and streamed answers.
func (s *stack) testOpenWebUIPassThrough(t *testing.T) {
	t.Helper()
	client := s.httpsClient(t)

	upload := bytes.Repeat([]byte("a"), 5<<20)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		aiURL+"/upload", bytes.NewReader(upload))
	require.NoError(t, err)
	req.Header.Set("X-User-Id", "forged")
	req.Header.Set("X-Gateway-Key", "forged")
	res, err := client.Do(req)
	require.NoError(t, err)
	raw, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.Equal(t, http.StatusOK, res.StatusCode, string(raw))
	var headers http.Header
	require.NoError(t, json.Unmarshal(raw, &headers))
	assert.Equal(t, []string{strconv.Itoa(len(upload))}, headers["X-Echo-Body-Length"])
	assert.Empty(t, headers["X-User-Id"])
	assert.Empty(t, headers["X-Gateway-Key"])

	res, err = client.Get(aiURL + "/stream")
	require.NoError(t, err)
	reader := bufio.NewReader(res.Body)
	first, err := reader.ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "one\n", first)
	second, err := reader.ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "two\n", second)
	require.NoError(t, res.Body.Close())
}

// The old tools server keeps its own redirects and health.
func (s *stack) testLegacyToolsPassThrough(t *testing.T) {
	t.Helper()
	visitor := s.visitor(t, nil)
	got := visitor.notFollowing().get(t, toolsURL+"/redirect")
	assert.Equal(t, http.StatusFound, got.status)
	assert.Equal(t, "/landing?from=old", got.location)
	assert.False(t, got.asksToSignIn())
	health := visitor.get(t, toolsURL+"/healthz")
	assert.Equal(t, http.StatusOK, health.status)
}
