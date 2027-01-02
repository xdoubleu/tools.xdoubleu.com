package httpclient_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/kit/httpclient"
)

type captureTransport struct {
	mu     sync.Mutex
	events []*sentry.Event
}

func (c *captureTransport) Configure(sentry.ClientOptions) {}
func (c *captureTransport) SendEvent(e *sentry.Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, e)
}
func (c *captureTransport) Flush(time.Duration) bool              { return true }
func (c *captureTransport) FlushWithContext(context.Context) bool { return true }
func (c *captureTransport) Close()                                {}

func captureHub(t *testing.T) (context.Context, *captureTransport) {
	t.Helper()
	tr := &captureTransport{mu: sync.Mutex{}, events: nil}
	client, err := sentry.NewClient(sentry.ClientOptions{Transport: tr})
	require.NoError(t, err)
	hub := sentry.NewHub(client, sentry.NewScope())
	return sentry.SetHubOnContext(context.Background(), hub), tr
}

func TestDoReportsOneIssuePerClientAfterRetries(t *testing.T) {
	httpclient.SetBackoffBase(1)
	t.Cleanup(func() { httpclient.SetBackoffBase(0) })
	srv := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter, _ *http.Request,
	) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	ctx, tr := captureHub(t)
	cfg := fastConfig()
	cfg.Name = "dead"
	c := httpclient.New(cfg)
	do := func() {
		_, err := c.Do(ctx, httpclient.NewRequest(http.MethodGet, srv.URL+"/x?token=s3cret"))
		require.NoError(t, err)
	}
	do()
	do()
	assert.Empty(t, tr.events, "a short gateway outage stays quiet")
	do()

	require.Len(t, tr.events, 1)
	assert.Equal(t, []string{"upstream", "dead"}, tr.events[0].Fingerprint)
	assert.NotContains(t, tr.events[0].Exception[0].Value, "s3cret")
}

func TestDoDoesNotReportSuccessOrClientErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter, _ *http.Request,
	) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	ctx, tr := captureHub(t)
	c := httpclient.New(fastConfig())
	_, err := c.Do(ctx, httpclient.NewRequest(http.MethodGet, srv.URL))
	require.NoError(t, err)
	assert.Empty(t, tr.events)
}

func TestInstrumentReportsServerErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter, _ *http.Request,
	) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	ctx, tr := captureHub(t)
	hc := httpclient.Instrument("plain", &http.Client{})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	res, err := hc.Do(req)
	require.NoError(t, err)
	res.Body.Close()

	require.Len(t, tr.events, 1)
	assert.Equal(t, []string{"upstream", "plain"}, tr.events[0].Fingerprint)
}

func TestInstrumentNilClientAndOK(t *testing.T) {
	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	srv := httptest.NewServer(handler)
	defer srv.Close()

	ctx, tr := captureHub(t)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	res, err := httpclient.Instrument("ok", nil).Do(req)
	require.NoError(t, err)
	res.Body.Close()
	assert.Empty(t, tr.events)
}

func TestGatewayStreakResetsOnSuccess(t *testing.T) {
	status := http.StatusServiceUnavailable
	srv := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter, _ *http.Request,
	) {
		w.WriteHeader(status)
	}))
	defer srv.Close()

	ctx, tr := captureHub(t)
	hc := httpclient.Instrument("flaky", &http.Client{})
	call := func() {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
		require.NoError(t, err)
		res, err := hc.Do(req)
		require.NoError(t, err)
		res.Body.Close()
	}
	call()
	call()
	status = http.StatusOK
	call()
	status = http.StatusServiceUnavailable
	call()
	call()
	assert.Empty(t, tr.events)
}

func TestIsGatewayStatus(t *testing.T) {
	assert.True(t, httpclient.IsGatewayStatus(502))
	assert.True(t, httpclient.IsGatewayStatus(504))
	assert.False(t, httpclient.IsGatewayStatus(500))
}
