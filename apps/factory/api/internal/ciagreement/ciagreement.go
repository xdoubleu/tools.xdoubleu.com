// Package ciagreement compares the local-ci and ci-pass verdicts of a commit.
package ciagreement

import (
	"context"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

//nolint:gochecknoglobals //Prometheus collectors are process-wide by design
var ciComparisons = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "factory_ci_comparisons_total",
	Help: "Commits where local-ci and ci-pass both finished, by outcome " +
		"(agree, false_green: local passed but ci-pass failed, false_red).",
}, []string{"outcome"})

// Store keeps the local-ci and ci-pass verdicts per commit.
type Store interface {
	Record(
		ctx context.Context,
		owner, repo, sha string,
		local, passed bool,
	) (domain.CIVerdicts, bool, error)
}

// Tally counts the commits on which the two agreed.
type Tally struct {
	store Store
}

// New returns a tally over store.
func New(store Store) *Tally {
	return &Tally{store: store}
}

// RecordLocalCI notes the local-ci verdict for a commit.
func (t *Tally) RecordLocalCI(
	ctx context.Context, owner, repo, sha string, passed bool,
) error {
	return t.record(ctx, owner, repo, sha, true, passed)
}

// RecordCIPass notes the ci-pass verdict for a commit.
func (t *Tally) RecordCIPass(
	ctx context.Context, owner, repo, sha string, passed bool,
) error {
	return t.record(ctx, owner, repo, sha, false, passed)
}

func (t *Tally) record(
	ctx context.Context, owner, repo, sha string, local, passed bool,
) error {
	v, complete, err := t.store.Record(ctx, owner, repo, sha, local, passed)
	if err != nil || !complete {
		return err
	}
	ciComparisons.WithLabelValues(ciOutcome(v.Local, v.CI)).Inc()
	return nil
}

func ciOutcome(local, ci bool) string {
	switch {
	case local == ci:
		return "agree"
	case local:
		return "false_green"
	default:
		return "false_red"
	}
}
