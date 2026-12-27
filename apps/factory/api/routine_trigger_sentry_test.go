package factory_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/gate/gatetest"
)

const sentrySecret = "sentry-client-secret"

func sentryBody(action string) string {
	return `{"action":"` + action + `","data":{
  "web_url":"https://sentry.example/alerts/7/",
  "metric_alert":{"id":"7","title":"p95 latency high",
    "alert_rule":{"name":"API latency"}}}}`
}

func postSentry(t *testing.T, env jobEnv, body, signature string) int {
	t.Helper()
	ts := httptest.NewServer(gatetest.BuildMux(env.app))
	t.Cleanup(ts.Close)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		ts.URL+"/factory/routine-trigger", strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Sentry-Hook-Signature", signature)
	resp, err := ts.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestASignedSentryMetricAlertQueuesTheSweep(t *testing.T) {
	env, _, _ := alertEnv(t)
	body := sentryBody("triggered")

	assert.Equal(t, http.StatusAccepted,
		postSentry(t, env, body, hmacHex(sentrySecret, body)))
	n, job := alertJobs(t)
	assert.Equal(t, 1, n)
	assert.Equal(t, "API latency:7", job.key)
	assert.Contains(t, job.context, `"summary":"p95 latency high"`)
	assert.Contains(t, job.context, `"source":"https://sentry.example/alerts/7/"`)
}

func TestSentryDeliveriesAreCheckedAgainstTheirOwnSecret(t *testing.T) {
	env, _, _ := alertEnv(t)
	body := sentryBody("triggered")

	assert.Equal(t, http.StatusUnauthorized,
		postSentry(t, env, body, hmacHex(alertSecret, body)))
	assert.Equal(t, http.StatusUnauthorized, postSentry(t, env, body, "zz"))
	n, _ := alertJobs(t)
	assert.Equal(t, 0, n)
}

func TestSentryResolvedAndOtherResourcesQueueNothing(t *testing.T) {
	env, _, _ := alertEnv(t)
	for _, body := range []string{
		sentryBody("resolved"),
		`{"action":"created","data":{"issue":{"id":"1"}}}`,
	} {
		assert.Equal(t, http.StatusAccepted,
			postSentry(t, env, body, hmacHex(sentrySecret, body)))
	}
	n, _ := alertJobs(t)
	assert.Equal(t, 0, n)

	assert.Equal(t, http.StatusBadRequest,
		postSentry(t, env, "{", hmacHex(sentrySecret, "{")))
}
