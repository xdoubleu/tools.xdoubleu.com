package alerts

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
)

const (
	webhookMaxBody = 1 << 20
	sentryHeader   = "Sentry-Hook-Signature"
	statusFiring   = "firing"
)

type processedCounts struct {
	Processed int `json:"processed"`
	Failed    int `json:"failed"`
}

func validBearer(secret, header string) bool {
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(secret)) == 1
}

func validHMAC(secret string, body []byte, header string) bool {
	got, err := hex.DecodeString(strings.TrimPrefix(header, "sha256="))
	if err != nil || len(got) == 0 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

func readWebhookBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, webhookMaxBody))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return nil, false
	}
	return body, true
}

func (a *Alerts) answerProcessed(
	w http.ResponseWriter, r *http.Request, events []domain.AlertEvent,
) {
	processed, failed := 0, 0
	for _, event := range events {
		processed++
		delivery, err := a.processEvent(r.Context(), event)
		if err != nil {
			failed++
			a.Logger.ErrorContext(r.Context(), "alert delivery failed",
				slog.Any("error", err), slog.String("source", event.Source),
				slog.String("rule", event.Rule))
			continue
		}
		if delivery.Status == domain.StatusFailed {
			failed++
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(processedCounts{
		Processed: processed, Failed: failed,
	})
}

// Alertmanager alert payload.
type alertmanagerAlert struct {
	Status       string            `json:"status"`
	Labels       map[string]string `json:"labels"`
	Annotations  map[string]string `json:"annotations"`
	Fingerprint  string            `json:"fingerprint"`
	StartsAt     string            `json:"startsAt"`
	EndsAt       string            `json:"endsAt"`
	GeneratorURL string            `json:"generatorURL"`
}

type alertmanagerBody struct {
	Alerts []alertmanagerAlert `json:"alerts"`
}

func alertmanagerEvents(body alertmanagerBody) []domain.AlertEvent {
	events := []domain.AlertEvent{}
	for _, alert := range body.Alerts {
		if alert.Status != "" && alert.Status != statusFiring {
			continue
		}
		labels := alert.Labels
		if labels == nil {
			labels = map[string]string{}
		}
		source := labels["source"]
		if source == "" {
			source = "prometheus"
		}
		rule := labels["alertname"]
		if rule == "" {
			rule = labels["rule"]
		}
		events = append(events, domain.AlertEvent{
			Source: source, Rule: rule, Fingerprint: alert.Fingerprint,
			Severity: labels["severity"], Summary: alert.Annotations["summary"],
			Description: alert.Annotations["description"],
			SourceURL:   alert.GeneratorURL, Labels: labels, Status: statusFiring,
		})
	}
	return events
}

// ingestAlertmanager accepts Alertmanager's webhook, authenticated by bearer
// token.
func (a *Alerts) ingestAlertmanager(w http.ResponseWriter, r *http.Request) {
	if a.settings.alertmanagerSecret == "" {
		http.Error(w, "not configured", http.StatusServiceUnavailable)
		return
	}
	if !validBearer(a.settings.alertmanagerSecret, r.Header.Get("Authorization")) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	body, ok := readWebhookBody(w, r)
	if !ok {
		return
	}
	var parsed alertmanagerBody
	if err := json.Unmarshal(body, &parsed); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	a.answerProcessed(w, r, alertmanagerEvents(parsed))
}

type sentryBody struct {
	Action string `json:"action"`
	Data   struct {
		WebURL      string `json:"web_url"`
		MetricAlert struct {
			ID        json.Number `json:"id"`
			Title     string      `json:"title"`
			AlertRule struct {
				Name string `json:"name"`
			} `json:"alert_rule"`
		} `json:"metric_alert"`
	} `json:"data"`
}

func sentryEvents(body sentryBody) []domain.AlertEvent {
	metric := body.Data.MetricAlert
	if body.Action != "triggered" || metric.AlertRule.Name == "" {
		return nil
	}
	return []domain.AlertEvent{{
		Source: "sentry", Rule: metric.AlertRule.Name,
		Fingerprint: metric.ID.String(), Severity: "", Summary: metric.Title,
		Description: "", SourceURL: body.Data.WebURL,
		Labels: map[string]string{}, Status: statusFiring,
	}}
}

// ingestSentry accepts Sentry's metric alert webhook, authenticated by its
// HMAC signature over the raw body.
func (a *Alerts) ingestSentry(w http.ResponseWriter, r *http.Request) {
	if a.settings.sentrySecret == "" {
		http.Error(w, "not configured", http.StatusServiceUnavailable)
		return
	}
	body, ok := readWebhookBody(w, r)
	if !ok {
		return
	}
	if !validHMAC(a.settings.sentrySecret, body, r.Header.Get(sentryHeader)) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var parsed sentryBody
	if err := json.Unmarshal(body, &parsed); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	a.answerProcessed(w, r, sentryEvents(parsed))
}

type grafanaAlert struct {
	Status       string            `json:"status"`
	Labels       map[string]string `json:"labels"`
	Annotations  map[string]string `json:"annotations"`
	Fingerprint  string            `json:"fingerprint"`
	GeneratorURL string            `json:"generatorURL"`
	DashboardURL string            `json:"dashboardURL"`
	PanelURL     string            `json:"panelURL"`
}

type posthogBody struct {
	Alerts       []grafanaAlert    `json:"alerts"`
	Rule         string            `json:"rule"`
	Fingerprint  string            `json:"fingerprint"`
	Severity     string            `json:"severity"`
	Summary      string            `json:"summary"`
	Source       string            `json:"source"`
	Status       string            `json:"status"`
	Labels       map[string]string `json:"labels"`
	Annotations  map[string]string `json:"annotations"`
	GeneratorURL string            `json:"generatorURL"`
	DashboardURL string            `json:"dashboardURL"`
	PanelURL     string            `json:"panelURL"`
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func derivedFingerprint(source, rule, severity, summary string) string {
	sum := sha256.Sum256([]byte(
		source + "|" + rule + "|" + severity + "|" + summary,
	))
	return hex.EncodeToString(sum[:])[:16]
}

func withFingerprint(event domain.AlertEvent) domain.AlertEvent {
	if event.Fingerprint == "" {
		event.Fingerprint = derivedFingerprint(
			event.Source, event.Rule, event.Severity, event.Summary,
		)
	}
	return event
}

func posthogEvents(body posthogBody) []domain.AlertEvent {
	events := []domain.AlertEvent{}
	if len(body.Alerts) > 0 {
		for _, alert := range body.Alerts {
			if alert.Status != "" && alert.Status != statusFiring {
				continue
			}
			labels := alert.Labels
			if labels == nil {
				labels = map[string]string{}
			}
			source := firstNonEmpty(labels["source"], "posthog")
			rule := firstNonEmpty(body.Rule, labels["alertname"], labels["rule"])
			severity := firstNonEmpty(labels["severity"], body.Severity)
			summary := firstNonEmpty(body.Summary, alert.Annotations["summary"])
			event := domain.AlertEvent{
				Source: source, Rule: rule, Fingerprint: alert.Fingerprint,
				Severity: severity, Summary: summary,
				Description: alert.Annotations["description"],
				SourceURL: firstNonEmpty(
					alert.PanelURL, alert.DashboardURL, alert.GeneratorURL,
					body.Source,
				),
				Labels: labels, Status: statusFiring,
			}
			events = append(events, withFingerprint(event))
		}
		return events
	}
	if body.Status != "" && body.Status != "firing" {
		return events
	}
	labels := body.Labels
	if labels == nil {
		labels = map[string]string{}
	}
	source := firstNonEmpty(labels["source"], "posthog")
	rule := firstNonEmpty(body.Rule, labels["alertname"], labels["rule"])
	severity := firstNonEmpty(body.Severity, labels["severity"])
	summary := firstNonEmpty(body.Summary, body.Annotations["summary"])
	event := domain.AlertEvent{
		Source: source, Rule: rule, Fingerprint: body.Fingerprint,
		Severity: severity, Summary: summary,
		Description: body.Annotations["description"],
		SourceURL: firstNonEmpty(
			body.PanelURL, body.DashboardURL, body.GeneratorURL, body.Source,
		),
		Labels: labels, Status: statusFiring,
	}
	events = append(events, withFingerprint(event))
	return events
}

// validStandardWebhook checks PostHog's Standard Webhooks signature:
// v1,base64(HMAC-SHA256(webhook-id + "." + webhook-timestamp + "." + body)).
func validStandardWebhook(secret string, header http.Header, body []byte) bool {
	id := header.Get("webhook-id")
	timestamp := header.Get("webhook-timestamp")
	signature := header.Get("webhook-signature")
	if id == "" || timestamp == "" || signature == "" {
		return false
	}
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || time.Since(time.Unix(seconds, 0)) > 5*time.Minute ||
		time.Until(time.Unix(seconds, 0)) > 5*time.Minute {
		return false
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil {
		key = []byte(secret)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + timestamp + "." + string(body)))
	want := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	for _, part := range strings.Fields(signature) {
		got, ok := strings.CutPrefix(part, "v1,")
		if ok && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1 {
			return true
		}
	}
	return false
}

// validPosthogAuth accepts a bearer token, PostHog's standard-webhook
// signature, or its X-Hub-Signature-256 HMAC.
func validPosthogAuth(secret string, header http.Header, body []byte) bool {
	if validBearer(secret, header.Get("Authorization")) {
		return true
	}
	if validStandardWebhook(secret, header, body) {
		return true
	}
	hexSignature := header.Get("X-Hub-Signature-256")
	if hexSignature == "" {
		return false
	}
	if validHMAC(secret, body, hexSignature) {
		return true
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	return err == nil && validHMAC(string(key), body, hexSignature)
}

// ingestPosthog accepts PostHog's alert destination webhook, authenticated by
// bearer token or PostHog's signing secret.
func (a *Alerts) ingestPosthog(w http.ResponseWriter, r *http.Request) {
	if a.settings.posthogSecret == "" {
		http.Error(w, "not configured", http.StatusServiceUnavailable)
		return
	}
	body, ok := readWebhookBody(w, r)
	if !ok {
		return
	}
	if !validPosthogAuth(a.settings.posthogSecret, r.Header, body) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var parsed posthogBody
	if err := json.Unmarshal(body, &parsed); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	a.answerProcessed(w, r, posthogEvents(parsed))
}
