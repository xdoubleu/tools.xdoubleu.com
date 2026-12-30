package alerts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
)

const (
	webhookMaxBody = 1 << 20
	statusFiring   = "firing"
)

type processedCounts struct {
	Processed int `json:"processed"`
	Failed    int `json:"failed"`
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

// ingestAlertmanager accepts Alertmanager's webhook. The gateway has already
// checked the Pocket ID ingest key in the address and says who sent it.
func (a *Alerts) ingestAlertmanager(w http.ResponseWriter, r *http.Request) {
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

// ingestSentry accepts Sentry's metric alert webhook. The gateway has already
// checked the Pocket ID ingest key in the address and says who sent it.
func (a *Alerts) ingestSentry(w http.ResponseWriter, r *http.Request) {
	body, ok := readWebhookBody(w, r)
	if !ok {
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

// ingestPosthog accepts PostHog's alert destination webhook. The gateway has
// already checked the Pocket ID ingest key in the address and says who sent it.
func (a *Alerts) ingestPosthog(w http.ResponseWriter, r *http.Request) {
	body, ok := readWebhookBody(w, r)
	if !ok {
		return
	}
	var parsed posthogBody
	if err := json.Unmarshal(body, &parsed); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	a.answerProcessed(w, r, posthogEvents(parsed))
}
