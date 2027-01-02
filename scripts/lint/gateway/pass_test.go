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

// Pocket ID is passed through directly: it owns its sign-in, without a gateway
// session or sign-in redirect.
func (s *stack) testPocketIDPassThrough(t *testing.T) {
	t.Helper()
	visitor := s.visitor(t, http.Header{
		"Cf-Connecting-Ip": {"203.0.113.5"},
		"X-User-Id":        {"forged"},
		"X-Gateway-Key":    {"forged"},
	})
	got := visitor.get(t, idURL+"/healthz")
	require.Equal(t, http.StatusNoContent, got.status, got.body)
	require.Equal(t, idURL+"/healthz", got.url)
}

// Cloudflare Tunnel reuses one origin TLS connection across hostnames, so the
// TLS ServerName and Host can disagree. Routing follows the Host.
func (s *stack) testHostnameRoutingIgnoresSNI(t *testing.T) {
	t.Helper()
	client := func(serverName string) *http.Client {
		c := s.httpsClient(t)
		transport, ok := c.Transport.(*http.Transport)
		require.True(t, ok)
		transport.TLSClientConfig = &tls.Config{
			RootCAs: s.certPool, ServerName: serverName,
		}
		return c
	}
	idOnMCP := client(mcpHost)
	res, err := idOnMCP.Get(idURL + "/healthz")
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusNoContent, res.StatusCode)

	mcpOnID := client("id.xdoubleu.com")
	res, err = mcpOnID.Get(mcpURL + "/.well-known/oauth-protected-resource")
	require.NoError(t, err)
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusOK, res.StatusCode, string(body))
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
