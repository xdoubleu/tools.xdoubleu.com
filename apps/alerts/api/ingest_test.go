package alerts_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	alerts "tools.xdoubleu.com/apps/alerts/api"
	"tools.xdoubleu.com/apps/alerts/api/internal/alertstest"
)

const (
	todosURL = "https://todos.example/hooks/abc"
	todosKey = "POST todos.example/hooks/abc"
	slackURL = "https://hooks.slack.com/services/T/B/X"
	slackKey = "POST hooks.slack.com/services/T/B/X"
)

func (w world) deliveries() []alerts.Delivery {
	w.t.Helper()
	status, resp := w.send(http.MethodGet, "/alerts/deliveries?limit=500", "")
	require.Equal(w.t, http.StatusOK, status, resp)
	return decode[[]alerts.Delivery](w.t, resp)
}

func (w world) todosAnswer(body string) {
	w.internet.Answers[todosKey] = func(alertstest.Request) (int, string) {
		return http.StatusOK, body
	}
}

func (w world) slackAnswer(status int, body string) {
	w.internet.Answers[slackKey] = func(alertstest.Request) (int, string) {
		return status, body
	}
}

func hmacHex(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func bearer(secret string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + secret}
}

func counts(t *testing.T, body string) processedCounts {
	t.Helper()
	return decode[processedCounts](t, body)
}

func TestAlertmanagerDeliversBoardAlertAsNormalizedEnvelope(t *testing.T) {
	w := newWorld(t)
	hook := w.createHook("Board", todosURL, "todos-token")
	w.todosAnswer(`{"created":true,"task":{"number":42}}`)
	w.createRule(map[string]any{
		"name": "High CPU", "enabled": true,
		"matchSource": "prometheus", "matchRule": "HighCPU",
		"matchSeverity": "critical", "destination": "board",
		"todosHookId": hook.ID, "section": "Ops",
		"labels": []string{"ops", "infra"}, "priority": 3,
	})
	body := `{"alerts":[{
		"status":"firing",
		"labels":{"source":"prometheus","alertname":"HighCPU",
			"severity":"critical","host":"a","zone":"z"},
		"annotations":{"summary":"CPU high","description":"CPU is 99%"},
		"fingerprint":"fp1",
		"startsAt":"2026-12-30T10:00:00Z",
		"endsAt":"0001-01-01T00:00:00Z",
		"generatorURL":"https://grafana/x"}]}`
	status, resp := w.ingest("/alerts/ingest/alertmanager", body,
		bearer("alertmanager-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 1, Failed: 0}, counts(t, resp))

	asked := w.internet.AskedAt(todosKey)
	require.Len(t, asked, 1)
	assert.Equal(t, "Bearer todos-token", asked[0].Header.Get("Authorization"))
	assert.Equal(t, "application/json", asked[0].Header.Get("Content-Type"))
	var sent map[string]any
	require.NoError(t, json.Unmarshal([]byte(asked[0].Sent), &sent))
	assert.NotContains(t, sent, "comment")
	assert.Equal(t, "prometheus|HighCPU|fp1", sent["externalId"])
	assert.Equal(t, "CPU high", sent["title"])
	assert.Equal(t, "Ops", sent["section"])
	assert.Equal(t, []any{"ops", "infra"}, sent["labels"])
	assert.Equal(t, float64(3), sent["priority"])
	assert.Equal(t,
		"Source: prometheus\nRule: HighCPU\nSeverity: critical\n"+
			"Summary: CPU high\nDescription: CPU is 99%\n"+
			"Link: https://grafana/x\n"+
			"Labels: alertname=HighCPU, host=a, severity=critical, source=prometheus, zone=z",
		sent["description"])

	got := w.deliveries()
	require.Len(t, got, 1)
	d := got[0]
	assert.Equal(t, "prometheus", d.Source)
	assert.Equal(t, "HighCPU", d.Rule)
	assert.Equal(t, "fp1", d.Fingerprint)
	assert.Equal(t, "critical", d.Severity)
	assert.Equal(t, "CPU high", d.Summary)
	assert.Equal(t, "https://grafana/x", d.SourceURL)
	assert.Equal(t, map[string]string{
		"source": "prometheus", "alertname": "HighCPU", "severity": "critical",
		"host": "a", "zone": "z",
	}, d.Labels)
	assert.Equal(t, "board", d.Destination)
	assert.Equal(t, "sent", d.Status)
	assert.Equal(t, "todos task #42 (created)", d.Result)
	assert.Empty(t, d.Error)

	// Updated responses and empty summaries use the rule name as title.
	w.todosAnswer(`{"created":false,"task":{"number":7}}`)
	body = `{"alerts":[{"labels":{"alertname":"HighCPU","severity":"critical"},
		"fingerprint":"fp2"}]}`
	status, resp = w.ingest("/alerts/ingest/alertmanager", body,
		bearer("alertmanager-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	asked = w.internet.AskedAt(todosKey)
	require.Len(t, asked, 2)
	require.NoError(t, json.Unmarshal([]byte(asked[1].Sent), &sent))
	assert.Equal(t, "prometheus|HighCPU|fp2", sent["externalId"])
	assert.Equal(t, "HighCPU", sent["title"])
	assert.Equal(t,
		"Source: prometheus\nRule: HighCPU\nSeverity: critical\nSummary: \n"+
			"Labels: alertname=HighCPU, severity=critical",
		sent["description"])
	got = w.deliveries()
	require.Len(t, got, 2)
	assert.Equal(t, "todos task #7 (updated)", got[0].Result)
}

func TestAlertmanagerAuthenticationAndParseErrors(t *testing.T) {
	body := `{"alerts":[]}`
	noSecret := newWorld(t, "ALERTMANAGER_WEBHOOK_SECRET")
	status, _ := noSecret.ingest("/alerts/ingest/alertmanager", body, nil)
	assert.Equal(t, http.StatusServiceUnavailable, status)

	w := newWorld(t)
	for name, headers := range map[string]map[string]string{
		"missing":      nil,
		"wrong bearer": bearer("guess"),
		"wrong scheme": {"Authorization": "Basic alertmanager-secret"},
		"empty bearer": {"Authorization": "Bearer "},
		"raw secret":   {"Authorization": "alertmanager-secret"},
	} {
		status, _ = w.ingest("/alerts/ingest/alertmanager", body, headers)
		assert.Equal(t, http.StatusUnauthorized, status, name)
	}
	status, _ = w.ingest("/alerts/ingest/alertmanager", "{",
		bearer("alertmanager-secret"))
	assert.Equal(t, http.StatusBadRequest, status)

	// Resolved alerts count as nothing processed.
	resolved := `{"alerts":[{"status":"resolved","labels":{"alertname":"X"}}]}`
	status, resp := w.ingest("/alerts/ingest/alertmanager", resolved,
		bearer("alertmanager-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 0, Failed: 0}, counts(t, resp))
}

func TestAlertmanagerMatchingSpecificityDisabledAndIgnored(t *testing.T) {
	w := newWorld(t)
	general := w.createHook("General", "https://todos.example/hooks/general", "g")
	specific := w.createHook("Specific", "https://todos.example/hooks/specific", "s")
	disabled := w.createHook("Disabled", "https://todos.example/hooks/disabled", "d")
	for _, url := range []string{
		"https://todos.example/hooks/general",
		"https://todos.example/hooks/specific",
		"https://todos.example/hooks/disabled",
	} {
		w.internet.Answers["POST "+strings.TrimPrefix(url, "https://")] =
			func(alertstest.Request) (int, string) {
				return http.StatusOK, `{"created":true,"task":{"number":1}}`
			}
	}
	w.createRule(map[string]any{
		"name": "Disabled", "enabled": false,
		"matchSource": "prometheus", "matchRule": "HighCPU",
		"matchSeverity": "critical", "destination": "board",
		"todosHookId": disabled.ID, "labels": []string{}, "priority": 0,
	})
	w.createRule(map[string]any{
		"name": "All Prometheus", "enabled": true,
		"matchSource": "prometheus", "destination": "board",
		"todosHookId": general.ID, "labels": []string{}, "priority": 0,
	})
	w.createRule(map[string]any{
		"name": "High CPU", "enabled": true,
		"matchSource": "prometheus", "matchRule": "HighCPU",
		"destination": "board", "todosHookId": specific.ID,
		"labels": []string{}, "priority": 0,
	})

	body := `{"alerts":[
		{"status":"firing","labels":{"alertname":"HighCPU",
		 "severity":"critical"},"fingerprint":"1"},
		{"status":"firing","labels":{"alertname":"Other",
		 "severity":"warning"},"fingerprint":"2"},
		{"status":"resolved","labels":{"alertname":"HighCPU"},"fingerprint":"3"},
		{"status":"firing","labels":{"source":"elsewhere",
		 "alertname":"Unknown"},"fingerprint":"4"}]}`
	status, resp := w.ingest("/alerts/ingest/alertmanager", body,
		bearer("alertmanager-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 3, Failed: 0}, counts(t, resp))
	assert.Len(t, w.internet.AskedAt("POST todos.example/hooks/specific"), 1)
	assert.Len(t, w.internet.AskedAt("POST todos.example/hooks/general"), 1)
	assert.Empty(t, w.internet.AskedAt("POST todos.example/hooks/disabled"))

	got := w.deliveries()
	require.Len(t, got, 3)
	byRule := map[string]alerts.Delivery{}
	for _, d := range got {
		byRule[d.Fingerprint] = d
	}
	assert.Equal(t, "sent", byRule["1"].Status)
	assert.Equal(t, "sent", byRule["2"].Status)
	ignored := byRule["4"]
	assert.Equal(t, "ignored", ignored.Status)
	assert.Empty(t, ignored.Destination)
	assert.Equal(t, "no matching rule", ignored.Error)
	assert.Empty(t, ignored.Result)
	assert.Equal(t, "elsewhere", ignored.Source)
	assert.Equal(t, "Unknown", ignored.Rule)
	assert.Equal(t, map[string]string{
		"source": "elsewhere", "alertname": "Unknown",
	}, ignored.Labels)
}

func TestTodosFailureIsRecordedAndCounted(t *testing.T) {
	w := newWorld(t)
	hook := w.createHook("Board", todosURL, "token")
	w.internet.Answers[todosKey] = func(alertstest.Request) (int, string) {
		return http.StatusInternalServerError, "boom"
	}
	w.createRule(map[string]any{
		"name": "All", "enabled": true, "destination": "board",
		"todosHookId": hook.ID, "labels": []string{}, "priority": 0,
	})
	body := `{"alerts":[{"status":"firing",
		"labels":{"alertname":"Any"},"fingerprint":"x"}]}`
	status, resp := w.ingest("/alerts/ingest/alertmanager", body,
		bearer("alertmanager-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 1, Failed: 1}, counts(t, resp))
	got := w.deliveries()
	require.Len(t, got, 1)
	assert.Equal(t, "failed", got[0].Status)
	assert.Contains(t, got[0].Error, "todos hook returned 500")
	assert.Empty(t, got[0].Result)

	// A 2xx with an unparseable body still counts as sent.
	w.todosAnswer("not json")
	status, resp = w.ingest("/alerts/ingest/alertmanager", body,
		bearer("alertmanager-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 1, Failed: 0}, counts(t, resp))
	assert.Equal(t, "todos", w.deliveries()[0].Result)
}

func TestSlackDeliveryPayloadAndMissingWebhook(t *testing.T) {
	w := newWorld(t)
	w.setSlack(slackURL)
	w.slackAnswer(http.StatusOK, "ok")
	w.createRule(map[string]any{
		"name": "Slack", "enabled": true, "matchSource": "prometheus",
		"destination": "slack", "labels": []string{}, "priority": 0,
	})
	body := `{"alerts":[{
		"status":"firing",
		"labels":{"alertname":"DiskFull","severity":"warning","host":"b"},
		"annotations":{"summary":"disk full"},
		"fingerprint":"fp",
		"generatorURL":"https://x"}]}`
	status, resp := w.ingest("/alerts/ingest/alertmanager", body,
		bearer("alertmanager-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 1, Failed: 0}, counts(t, resp))
	asked := w.internet.AskedAt(slackKey)
	require.Len(t, asked, 1)
	assert.Equal(t, "application/json", asked[0].Header.Get("Content-Type"))
	var sent map[string]string
	require.NoError(t, json.Unmarshal([]byte(asked[0].Sent), &sent))
	assert.Equal(t,
		"[warning] DiskFull\nSource: prometheus\nSummary: disk full\n"+
			"Link: https://x\nLabels: alertname=DiskFull, host=b, severity=warning",
		sent["text"])
	got := w.deliveries()
	require.Len(t, got, 1)
	assert.Equal(t, "sent", got[0].Status)
	assert.Equal(t, "slack", got[0].Destination)
	assert.Equal(t, "slack", got[0].Result)
}

func TestSlackWithoutWebhookIsAFailedDelivery(t *testing.T) {
	w := newWorld(t)
	w.createRule(map[string]any{
		"name": "Slack", "enabled": true, "destination": "slack",
		"labels": []string{}, "priority": 0,
	})
	body := `{"alerts":[{"status":"firing",
		"labels":{"alertname":"Any"},"fingerprint":"x"}]}`
	status, resp := w.ingest("/alerts/ingest/alertmanager", body,
		bearer("alertmanager-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 1, Failed: 1}, counts(t, resp))
	got := w.deliveries()
	require.Len(t, got, 1)
	assert.Equal(t, "failed", got[0].Status)
	assert.Equal(t, "Slack webhook is not set", got[0].Error)
	assert.Empty(t, got[0].Result)
}

func TestBothDestinationsCombineSuccessAndErrors(t *testing.T) {
	w := newWorld(t)
	hook := w.createHook("Board", todosURL, "token")
	w.setSlack(slackURL)
	w.createRule(map[string]any{
		"name": "Both", "enabled": true, "destination": "both",
		"todosHookId": hook.ID, "labels": []string{}, "priority": 0,
	})
	body := `{"alerts":[{"status":"firing",
		"labels":{"alertname":"Any"},"fingerprint":"x"}]}`
	w.todosAnswer(`{"created":true,"task":{"number":5}}`)
	w.slackAnswer(http.StatusInternalServerError, "bad")

	status, resp := w.ingest("/alerts/ingest/alertmanager", body,
		bearer("alertmanager-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 1, Failed: 1}, counts(t, resp))
	got := w.deliveries()
	require.Len(t, got, 1)
	assert.Equal(t, "failed", got[0].Status)
	assert.Equal(t, "both", got[0].Destination)
	assert.Equal(t, "todos task #5 (created)", got[0].Result)
	assert.Contains(t, got[0].Error, "slack webhook returned 500")
	assert.Len(t, w.internet.AskedAt(todosKey), 1)
	assert.Len(t, w.internet.AskedAt(slackKey), 1)

	w.slackAnswer(http.StatusOK, "ok")
	status, resp = w.ingest("/alerts/ingest/alertmanager", body,
		bearer("alertmanager-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 1, Failed: 0}, counts(t, resp))
	got = w.deliveries()
	assert.Equal(t, "sent", got[0].Status)
	assert.Equal(t, "todos task #5 (created); slack", got[0].Result)
	assert.Empty(t, got[0].Error)

	w.internet.Answers[todosKey] = func(alertstest.Request) (int, string) {
		return http.StatusInternalServerError, "bad"
	}
	w.slackAnswer(http.StatusInternalServerError, "bad")
	status, resp = w.ingest("/alerts/ingest/alertmanager", body,
		bearer("alertmanager-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 1, Failed: 1}, counts(t, resp))
	got = w.deliveries()
	assert.Equal(t, "failed", got[0].Status)
	assert.Empty(t, got[0].Result)
	assert.Contains(t, got[0].Error, "todos hook returned 500")
	assert.Contains(t, got[0].Error, "slack webhook returned 500")
	assert.Contains(t, got[0].Error, "; ")
}

func TestSentryIngestSignatureAndEvents(t *testing.T) {
	w := newWorld(t)
	w.setSlack(slackURL)
	w.slackAnswer(http.StatusOK, "ok")
	w.createRule(map[string]any{
		"name": "Sentry", "enabled": true, "matchSource": "sentry",
		"destination": "slack", "labels": []string{}, "priority": 0,
	})
	sentryBody := func(action, id string) string {
		return fmt.Sprintf(`{"action":%q,"data":{
			"web_url":"https://sentry.example/alerts/7/",
			"metric_alert":{"id":%q,"title":"p95 latency high",
				"alert_rule":{"name":"API latency"}}}}`, action, id)
	}
	body := sentryBody("triggered", "7")
	status, resp := w.ingest("/alerts/ingest/sentry", body, map[string]string{
		"Sentry-Hook-Signature": hmacHex("sentry-secret", body),
	})
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 1, Failed: 0}, counts(t, resp))
	got := w.deliveries()
	require.Len(t, got, 1)
	d := got[0]
	assert.Equal(t, "sentry", d.Source)
	assert.Equal(t, "API latency", d.Rule)
	assert.Equal(t, "7", d.Fingerprint)
	assert.Equal(t, "", d.Severity)
	assert.Equal(t, "p95 latency high", d.Summary)
	assert.Equal(t, "https://sentry.example/alerts/7/", d.SourceURL)
	assert.Empty(t, d.Labels)
	assert.Equal(t, "sent", d.Status)

	// An optional sha256= prefix is accepted.
	body = sentryBody("triggered", "8")
	status, resp = w.ingest("/alerts/ingest/sentry", body, map[string]string{
		"Sentry-Hook-Signature": "sha256=" + hmacHex("sentry-secret", body),
	})
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 1, Failed: 0}, counts(t, resp))
	assert.Len(t, w.deliveries(), 2)

	for name, sig := range map[string]string{
		"missing": "", "bad hex": "zz", "wrong secret": hmacHex("other", body),
	} {
		headers := map[string]string{}
		if sig != "" {
			headers["Sentry-Hook-Signature"] = sig
		}
		status, _ = w.ingest("/alerts/ingest/sentry", body, headers)
		assert.Equal(t, http.StatusUnauthorized, status, name)
	}

	for _, ignored := range []string{
		sentryBody("resolved", "9"),
		`{"action":"created","data":{"issue":{"id":"1"}}}`,
	} {
		status, resp = w.ingest("/alerts/ingest/sentry", ignored, map[string]string{
			"Sentry-Hook-Signature": hmacHex("sentry-secret", ignored),
		})
		require.Equal(t, http.StatusAccepted, status, resp)
		assert.Equal(t, processedCounts{Processed: 0, Failed: 0}, counts(t, resp))
	}
	assert.Len(t, w.deliveries(), 2)

	status, _ = w.ingest("/alerts/ingest/sentry", "{", map[string]string{
		"Sentry-Hook-Signature": hmacHex("sentry-secret", "{"),
	})
	assert.Equal(t, http.StatusBadRequest, status)

	noSecret := newWorld(t, "ALERTS_SENTRY_WEBHOOK_SECRET")
	status, _ = noSecret.ingest("/alerts/ingest/sentry", body, map[string]string{
		"Sentry-Hook-Signature": hmacHex("sentry-secret", body),
	})
	assert.Equal(t, http.StatusServiceUnavailable, status)
}

func TestPosthogIngestFlatAndGrafanaArray(t *testing.T) {
	w := newWorld(t)
	w.setSlack(slackURL)
	w.slackAnswer(http.StatusOK, "ok")
	w.createRule(map[string]any{
		"name": "PostHog", "enabled": true, "matchSource": "posthog",
		"destination": "slack", "labels": []string{}, "priority": 0,
	})

	// Missing and wrong bearer.
	for _, headers := range []map[string]string{nil, bearer("guess")} {
		status, _ := w.ingest("/alerts/ingest/posthog", `{}`, headers)
		assert.Equal(t, http.StatusUnauthorized, status)
	}
	status, _ := w.ingest("/alerts/ingest/posthog", "{", bearer("posthog-secret"))
	assert.Equal(t, http.StatusBadRequest, status)

	flat := `{"rule":"SignupDrop","severity":"warning",
		"summary":"signups fell","source":"https://eu.posthog.com/insights/7",
		"labels":{"env":"prod"},"status":"firing"}`
	status, resp := w.ingest("/alerts/ingest/posthog", flat, bearer("posthog-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 1, Failed: 0}, counts(t, resp))
	got := w.deliveries()
	require.Len(t, got, 1)
	sum := sha256.Sum256([]byte("posthog|SignupDrop|warning|signups fell"))
	assert.Equal(t, hex.EncodeToString(sum[:])[:16], got[0].Fingerprint)
	assert.Equal(t, "posthog", got[0].Source)
	assert.Equal(t, "SignupDrop", got[0].Rule)
	assert.Equal(t, "warning", got[0].Severity)
	assert.Equal(t, "signups fell", got[0].Summary)
	assert.Equal(t, "https://eu.posthog.com/insights/7", got[0].SourceURL)
	assert.Equal(t, map[string]string{"env": "prod"}, got[0].Labels)

	// Resolved flat bodies process nothing.
	resolved := `{"rule":"SignupDrop","status":"resolved"}`
	status, resp = w.ingest("/alerts/ingest/posthog", resolved, bearer("posthog-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 0, Failed: 0}, counts(t, resp))

	// Grafana-like alerts array, firing only; source from labels and URL from panel.
	array := `{"alerts":[
		{"status":"firing",
		 "labels":{"source":"posthog","alertname":"GrafanaRule",
		   "severity":"error","team":"x"},
		 "annotations":{"summary":"arr sum","description":"arr desc"},
		 "fingerprint":"afp","panelURL":"https://panel/1"},
		{"status":"resolved","labels":{"alertname":"GrafanaRule"},"fingerprint":"r"}]}`
	status, resp = w.ingest("/alerts/ingest/posthog", array, bearer("posthog-secret"))
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 1, Failed: 0}, counts(t, resp))
	got = w.deliveries()
	require.Len(t, got, 2)
	d := got[0]
	assert.Equal(t, "posthog", d.Source)
	assert.Equal(t, "GrafanaRule", d.Rule)
	assert.Equal(t, "afp", d.Fingerprint)
	assert.Equal(t, "error", d.Severity)
	assert.Equal(t, "arr sum", d.Summary)
	assert.Equal(t, "https://panel/1", d.SourceURL)
	assert.Equal(t, map[string]string{
		"source": "posthog", "alertname": "GrafanaRule", "severity": "error", "team": "x",
	}, d.Labels)

	noSecret := newWorld(t, "POSTHOG_WEBHOOK_SECRET")
	status, _ = noSecret.ingest("/alerts/ingest/posthog", flat, bearer("posthog-secret"))
	assert.Equal(t, http.StatusServiceUnavailable, status)
}

func TestPosthogStandardWebhookSignature(t *testing.T) {
	w := newWorld(t)
	w.setSlack(slackURL)
	w.slackAnswer(http.StatusOK, "ok")
	w.createRule(map[string]any{
		"name": "PostHog", "enabled": true, "matchSource": "posthog",
		"destination": "slack", "labels": []string{}, "priority": 0,
	})
	body := `{"rule":"Drop","severity":"warning","summary":"down"}`
	id, stamp := "msg_1", strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte("posthog-secret"))
	mac.Write([]byte(id + "." + stamp + "." + body))
	sig := "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
	headers := map[string]string{
		"webhook-id": id, "webhook-timestamp": stamp, "webhook-signature": sig,
	}
	status, resp := w.ingest("/alerts/ingest/posthog", body, headers)
	require.Equal(t, http.StatusAccepted, status, resp)
	assert.Equal(t, processedCounts{Processed: 1, Failed: 0}, counts(t, resp))

	headers["webhook-signature"] = "v1,bad"
	status, _ = w.ingest("/alerts/ingest/posthog", body, headers)
	assert.Equal(t, http.StatusUnauthorized, status)
}
