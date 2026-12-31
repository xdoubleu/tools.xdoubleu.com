package gateway_test

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The gateway must boot while its public issuer is unreachable: Pocket ID's
// discovery document, keys and token endpoint are fetched internally, and only
// the browser's authorization redirect uses the public id.xdoubleu.com name.
func TestGatewayBootsWithoutPublicOIDCIssuer(t *testing.T) {
	if os.Getenv("GATEWAY_TEST") == "" {
		t.Skip("needs Docker: GATEWAY_TEST=1")
	}
	s := startStack(t)
	require.Eventually(t, func() bool {
		return docker(t, "inspect", "--format", "{{.State.Health.Status}}",
			s.name("gateway")) == "healthy"
	}, startTimeout, 500*time.Millisecond, "gateway Docker healthcheck becomes healthy")
	raw := docker(t, "inspect", "--format", "{{json .Config.Env}}", s.name("gateway"))
	var env []string
	require.NoError(t, json.Unmarshal([]byte(raw), &env))
	options := []string{"-p", "127.0.0.1::443"}
	for _, item := range env {
		key, _, _ := strings.Cut(item, "=")
		if key == "HOSTNAME" {
			continue
		}
		if key == "POCKET_ID_URL" {
			item = "POCKET_ID_URL=https://id.gateway-test.invalid"
		}
		options = append(options, "-e", item)
	}
	s.run(t, "gateway-bootstrap", s.name("gateway"), options...)
	address := s.port(t, "gateway-bootstrap", "443")
	client := &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		TLSClientConfig:   &tls.Config{RootCAs: s.certPool},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			//nolint:exhaustruct // defaults are fine
			return (&net.Dialer{}).DialContext(ctx, network, address)
		},
	}}
	require.Eventually(t, func() bool {
		req, err := http.NewRequestWithContext(
			t.Context(), http.MethodGet, "https://polls.xdoubleu.com/healthz", nil)
		if err != nil {
			return false
		}
		res, err := client.Do(req)
		if err != nil {
			return false
		}
		defer res.Body.Close()
		return res.StatusCode == http.StatusOK
	}, startTimeout, every, "bootstrap gateway healthy")

	// OIDC is active and sends the visitor to the public authorization endpoint.
	browser := &http.Client{
		Transport: client.Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := browser.Get("https://polls.xdoubleu.com/")
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusFound, res.StatusCode)
	assert.True(t, strings.HasPrefix(res.Header.Get("Location"),
		"https://id.gateway-test.invalid/authorize"),
		res.Header.Get("Location"))
}
