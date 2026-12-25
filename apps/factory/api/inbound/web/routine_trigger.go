package web

import (
	"context"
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

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/alerting"
	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

// signatureHeader carries the hex HMAC-SHA256 of the body, which Grafana's
// webhook contact point sets from its hmacSecret.
const signatureHeader = "X-Grafana-Alerting-Signature"

// sentryHeader carries the hex HMAC-SHA256 of the body, which a Sentry
// integration webhook signs with the integration's client secret.
const sentryHeader = "Sentry-Hook-Signature"

// sentryRoutine is the routine Sentry alerts queue; Sentry has no label field.
const sentryRoutine = "nightly-maintenance-sweep"

// alertTrigger queues the routine a firing alert names.
type alertTrigger interface {
	Trigger(ctx context.Context, alert alerting.Alert) (alerting.AlertResult, error)
}

// RoutineTrigger serves POST /factory/routine-trigger: Grafana's webhook contact
// point, PostHog alert destinations and Alertmanager post firing rules here, each
// naming the routine to run in its `routine` label and the repo it runs in (an id
// or owner/name) in a `repo` label or field; without one, the default repo.
type RoutineTrigger struct {
	Alerts alertTrigger
	Logger *slog.Logger
	// Secret signs the deliveries (HMAC) or is the bearer token; empty answers
	// 503.
	Secret string
	// SentrySecret is the Sentry integration's client secret; empty answers 401
	// to Sentry deliveries.
	SentrySecret string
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
	token, ok := bearerToken(header)
	return ok && subtle.ConstantTimeCompare([]byte(token), []byte(secret)) == 1
}

// bearerToken is the token of an `Authorization: Bearer <token>` header.
func bearerToken(header string) (string, bool) {
	token, ok := strings.CutPrefix(header, "Bearer ")
	return token, ok && token != ""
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
	Repo        string            `json:"repo"`
	Rule        string            `json:"rule"`
	Fingerprint string            `json:"fingerprint"`
	Severity    string            `json:"severity"`
	Summary     string            `json:"summary"`
	Source      string            `json:"source"`
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
}

// repoRef is the repo the flat body names: its `repo` field, else its `repo` label.
func (b triggerBody) repoRef() string {
	if b.Repo != "" {
		return b.Repo
	}
	return b.Labels["repo"]
}

// alerts is the firing alerts of the body; a resolved one queues nothing.
func (b triggerBody) alerts() []alerting.Alert {
	out := []alerting.Alert{}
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
		out = append(out, alerting.Alert{
			Repo: uuid.Nil, RepoRef: a.Labels["repo"], Routine: a.Labels["routine"],
			Rule: rule, Fingerprint: a.Fingerprint,
			Severity: a.Labels["severity"], Summary: a.Annotations["summary"],
			Source: source, Labels: a.Labels,
		})
	}
	if len(b.Alerts) == 0 && (b.Status == "" || b.Status == "firing") {
		out = append(out, alerting.Alert{
			Repo: uuid.Nil, RepoRef: b.repoRef(), Routine: b.Routine, Rule: b.Rule,
			Fingerprint: b.Fingerprint,
			Severity:    b.Severity, Summary: b.Summary, Source: b.Source,
			Labels: b.Labels,
		})
	}
	return out
}

// sentryBody is a Sentry integration webhook; only metric alerts map to an
// alert.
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

// alerts is the triggered metric alert of the body; resolved ones and other
// resources queue nothing.
func (b sentryBody) alerts() []alerting.Alert {
	m := b.Data.MetricAlert
	if b.Action != "triggered" || m.AlertRule.Name == "" {
		return nil
	}
	return []alerting.Alert{{
		Repo: uuid.Nil, RepoRef: "", Routine: sentryRoutine, Rule: m.AlertRule.Name,
		Fingerprint: m.ID.String(), Severity: "", Summary: m.Title,
		Source: b.Data.WebURL, Labels: nil,
	}}
}

// webhookMaxBody caps a delivery.
const webhookMaxBody = 1 << 20

// Handle queues the routine of each firing alert. A valid signature or bearer
// token is the only authentication.
func (t *RoutineTrigger) Handle(w http.ResponseWriter, r *http.Request) {
	sentry := r.Header.Get(sentryHeader) != ""
	if t.Secret == "" && !sentry {
		http.Error(w, "not configured", http.StatusServiceUnavailable)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, webhookMaxBody))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var authed bool
	if sentry {
		authed = t.SentrySecret != "" &&
			validHMAC(t.SentrySecret, body, r.Header.Get(sentryHeader))
	} else {
		authed = validHMAC(t.Secret, body, r.Header.Get(signatureHeader)) ||
			validBearer(t.Secret, r.Header.Get("Authorization"))
	}
	if !authed {
		t.Logger.WarnContext(r.Context(), "routine trigger: bad credentials")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var alerts []alerting.Alert
	if sentry {
		var parsed sentryBody
		if err = json.Unmarshal(body, &parsed); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		alerts = parsed.alerts()
	} else {
		var parsed triggerBody
		if err = json.Unmarshal(body, &parsed); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		alerts = parsed.alerts()
	}
	queueAlerts(w, r, t.Alerts, t.Logger, alerts)
}

// queueAlerts queues the routine of each alert and answers with the count per
// result.
func queueAlerts(
	w http.ResponseWriter,
	r *http.Request,
	jobs alertTrigger,
	logger *slog.Logger,
	alerts []alerting.Alert,
) {
	counts := map[string]int{}
	for _, alert := range alerts {
		result, err := jobs.Trigger(r.Context(), alert)
		if errors.Is(err, domain.ErrInvalid) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err != nil {
			logger.ErrorContext(r.Context(), "routine trigger: queueing failed",
				"error", err, "rule", alert.Rule, "routine", alert.Routine)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		counts[string(result)]++
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(counts)
}
