package services

import (
	"context"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

//nolint:gochecknoglobals //Prometheus collectors are process-wide by design
var ciComparisons = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "factory_ci_comparisons_total",
	Help: "Commits where local-ci and ci-pass both finished, by outcome " +
		"(agree, false_green: local passed but ci-pass failed, false_red).",
}, []string{"outcome"})

// RecordLocalCI notes the local-ci verdict for a commit.
func (s *JobService) RecordLocalCI(
	ctx context.Context, owner, repo, sha string, passed bool,
) error {
	return s.recordCI(ctx, owner, repo, sha, true, passed)
}

// RecordCIPass notes the ci-pass verdict for a commit.
func (s *JobService) RecordCIPass(
	ctx context.Context, owner, repo, sha string, passed bool,
) error {
	return s.recordCI(ctx, owner, repo, sha, false, passed)
}

func (s *JobService) recordCI(
	ctx context.Context, owner, repo, sha string, local, passed bool,
) error {
	v, complete, err := s.ciAgreements.Record(ctx, owner, repo, sha, local, passed)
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
