package http

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"tools.xdoubleu.com/wardkeep/services"
)

// signatureHeader carries the hex HMAC-SHA256 of the body, which Grafana's
// webhook contact point sets from its hmacSecret.
const signatureHeader = "X-Grafana-Alerting-Signature"

// RoutineTrigger serves POST /factory/routine-trigger: Grafana's webhook contact
// point, PostHog alert destinations and Alertmanager post firing rules here, each
// naming the routine to run in its `routine` label.
type RoutineTrigger struct {
	Jobs   *services.JobService
	Logger *slog.Logger
	// Secret signs the deliveries (HMAC) or is the bearer token; empty answers
	// 503.
	Secret string
}

// validHMAC checks the hex HMAC-SHA256 of the body, with or without a `sha256=`
// prefix.
func validHMAC(secret string, body []byte, header string) bool {
	got, err := hex.DecodeString(strings.TrimPrefix(header, "sha256="))
	if err != nil || len(got) == 0 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

// validBearer checks an `Authorization: Bearer <secret>` header in constant time,
// for senders that cannot sign a body (Alertmanager).
func validBearer(secret, header string) bool {
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(secret)) == 1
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

// triggerBody is a Grafana notification (Alerts) or, for PostHog and anything
// else, one alert in the flat fields.
type triggerBody struct {
	Alerts      []grafanaAlert    `json:"alerts"`
	Routine     string            `json:"routine"`
	Rule        string            `json:"rule"`
	Fingerprint string            `json:"fingerprint"`
	Severity    string            `json:"severity"`
	Summary     string            `json:"summary"`
	Source      string            `json:"source"`
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
}

// alerts is the firing alerts of the body; a resolved one queues nothing.
func (b triggerBody) alerts() []services.Alert {
	out := []services.Alert{}
	for _, a := range b.Alerts {
		if a.Status != "" && a.Status != "firing" {
			continue
		}
		rule := a.Labels["__alert_rule_uid__"]
		if rule == "" {
			rule = a.Labels["alertname"]
		}
		source := a.PanelURL
		if source == "" {
			source = a.DashboardURL
		}
		if source == "" {
			source = a.GeneratorURL
		}
		out = append(out, services.Alert{
			Routine: a.Labels["routine"], Rule: rule, Fingerprint: a.Fingerprint,
			Severity: a.Labels["severity"], Summary: a.Annotations["summary"],
			Source: source, Labels: a.Labels,
		})
	}
	if len(b.Alerts) == 0 && (b.Status == "" || b.Status == "firing") {
		out = append(out, services.Alert{
			Routine: b.Routine, Rule: b.Rule, Fingerprint: b.Fingerprint,
			Severity: b.Severity, Summary: b.Summary, Source: b.Source,
			Labels: b.Labels,
		})
	}
	return out
}

// webhookMaxBody caps a delivery.
const webhookMaxBody = 1 << 20

// Handle queues the routine of each firing alert. A valid signature or bearer
// token is the only authentication.
func (t *RoutineTrigger) Handle(w http.ResponseWriter, r *http.Request) {
	if t.Secret == "" {
		http.Error(w, "not configured", http.StatusServiceUnavailable)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, webhookMaxBody))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !validHMAC(t.Secret, body, r.Header.Get(signatureHeader)) &&
		!validBearer(t.Secret, r.Header.Get("Authorization")) {
		t.Logger.WarnContext(r.Context(), "routine trigger: bad credentials")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var parsed triggerBody
	if err = json.Unmarshal(body, &parsed); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	counts := map[string]int{}
	for _, alert := range parsed.alerts() {
		result, triggerErr := t.Jobs.TriggerAlert(r.Context(), alert)
		if errors.Is(triggerErr, services.ErrInvalid) {
			http.Error(w, triggerErr.Error(), http.StatusBadRequest)
			return
		}
		if triggerErr != nil {
			t.Logger.ErrorContext(r.Context(), "routine trigger: queueing failed",
				"error", triggerErr, "rule", alert.Rule, "routine", alert.Routine)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		counts[string(result)]++
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(counts)
}
