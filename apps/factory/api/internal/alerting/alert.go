package alerting

import (
	"encoding/json"
	"sort"

	"github.com/google/uuid"
)

// Alert is a firing rule, from Alertmanager or PostHog, that names the routine to run.
type Alert struct {
	// Repo is the repo whose webhook received the alert; uuid.Nil from the global
	// one. A set Repo only queues a routine of that repo.
	Repo uuid.UUID
	// RepoRef names the repo whose routine to run, as its id or owner/name, from
	// the global webhook; empty means DefaultAlertRepo. Ignored when Repo is set.
	RepoRef     string
	Routine     string
	Rule        string
	Fingerprint string
	Severity    string
	Summary     string
	// Source is the object the rule maps to: an insight link.
	Source string
	Labels map[string]string
}

func (a Alert) key() string {
	return a.Rule + ":" + a.Fingerprint
}

func (a Alert) context() (string, error) {
	labels := map[string]string{}
	names := make([]string, 0, len(a.Labels))
	for name := range a.Labels {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names[:min(len(names), maxAlertLabel)] {
		labels[clip(name)] = clip(a.Labels[name])
	}
	raw, err := json.Marshal(alertContext{
		Rule: clip(a.Rule), Fingerprint: clip(a.Fingerprint),
		Severity: clip(a.Severity), Summary: clip(a.Summary),
		Source: clip(a.Source), Labels: labels,
	})
	return string(raw), err
}
