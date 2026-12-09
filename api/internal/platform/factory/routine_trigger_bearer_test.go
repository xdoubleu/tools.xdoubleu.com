package factory_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/kit/testhelper"
)

// alertmanagerBody is an Alertmanager v4 webhook payload.
const alertmanagerBody = `{
  "version": "4",
  "groupKey": "{}:{alertname=\"HostCPUHigh\"}",
  "truncatedAlerts": 0,
  "status": "firing",
  "receiver": "factory",
  "groupLabels": {"alertname": "HostCPUHigh"},
  "commonLabels": {"alertname": "HostCPUHigh", "routine": "nightly-maintenance-sweep", "severity": "warning"},
  "commonAnnotations": {"summary": "CPU above 80%"},
  "externalURL": "http://alertmanager:9093",
  "alerts": [{
    "status": "firing",
    "labels": {"alertname": "HostCPUHigh", "routine": "nightly-maintenance-sweep", "severity": "warning", "instance": "api:9090"},
    "annotations": {"summary": "CPU above 80%"},
    "startsAt": "2026-12-09T10:00:00.000Z",
    "endsAt": "0001-01-01T00:00:00Z",
    "generatorURL": "http://prometheus:9090/graph?g0.expr=cpu",
    "fingerprint": "a1b2c3d4e5f60708"
  }]
}`

func postBearer(t *testing.T, env jobEnv, body, authorization string) int {
	t.Helper()
	ts := httptest.NewServer(testhelper.BuildMux(env.app))
	t.Cleanup(ts.Close)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		ts.URL+"/factory/routine-trigger", strings.NewReader(body))
	require.NoError(t, err)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	resp, err := ts.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestTheTriggerAcceptsABearerTokenFromAlertmanager(t *testing.T) {
	env, _, _ := alertEnv(t)

	assert.Equal(t, http.StatusUnauthorized, postBearer(t, env, alertmanagerBody, ""))
	assert.Equal(t, http.StatusUnauthorized,
		postBearer(t, env, alertmanagerBody, "Bearer wrong"))
	assert.Equal(t, http.StatusUnauthorized,
		postBearer(t, env, alertmanagerBody, "Bearer "))
	assert.Equal(t, http.StatusUnauthorized,
		postBearer(t, env, alertmanagerBody, alertSecret))
	n, _ := alertJobs(t)
	assert.Equal(t, 0, n)

	assert.Equal(t, http.StatusAccepted,
		postBearer(t, env, alertmanagerBody, "Bearer "+alertSecret))
	n, job := alertJobs(t)
	assert.Equal(t, 1, n)
	assert.Equal(t, "HostCPUHigh:a1b2c3d4e5f60708", job.key)
	assert.Contains(t, job.context, `"summary":"CPU above 80%"`)
	assert.Contains(t, job.context,
		`"source":"http://prometheus:9090/graph?g0.expr=cpu"`)
}

func TestASignedGrafanaDeliveryStillQueuesTheRoutine(t *testing.T) {
	env, _, _ := alertEnv(t)
	body := grafanaBody(t, "firing", "warning", "nightly-maintenance-sweep", "g1")

	assert.Equal(t, http.StatusAccepted, fire(t, env, body))
	n, _ := alertJobs(t)
	assert.Equal(t, 1, n)
}
