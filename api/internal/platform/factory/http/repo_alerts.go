package http

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/platform/factory/internal/services"
)

// RepoAlerts serves POST /factory/alerts/{repo}: a repo's own alert webhook. The
// repo's generated secret, sent as a bearer token, is the only authentication,
// and its alerts only queue routines of that repo. The body is Alertmanager's,
// Grafana's or the flat one of RoutineTrigger.
type RepoAlerts struct {
	Jobs   *services.JobService
	Repos  *services.RepoService
	Logger *slog.Logger
}

// Handle queues the routine of each firing alert of the repo.
func (t *RepoAlerts) Handle(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("repo"))
	token, _ := bearerToken(r.Header.Get("Authorization"))
	if err != nil || !t.Repos.AlertSecretValid(r.Context(), id, token) {
		t.Logger.WarnContext(r.Context(), "repo alerts: bad credentials")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, webhookMaxBody))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var parsed triggerBody
	if err = json.Unmarshal(body, &parsed); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	alerts := parsed.alerts()
	for i := range alerts {
		alerts[i].Repo = id
	}
	queueAlerts(w, r, t.Jobs, t.Logger, alerts)
}
