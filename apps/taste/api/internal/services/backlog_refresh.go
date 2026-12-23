package services

import (
	"context"
	"errors"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
)

type backlogReader interface {
	Owned(
		ctx context.Context,
		subject string,
		include func(appName string) bool,
	) ([]consumption.BacklogItem, error)
}

// BacklogRefreshService refreshes the triage verdicts of a subject's lists
// from the apps' current backlogs.
type BacklogRefreshService struct {
	backlog    backlogReader
	triage     triageRefresher
	configured bool
}

// triageRefresher is what the refresh needs of TriageService.
type triageRefresher interface {
	RefreshVerdicts(ctx context.Context, in TriageInput) error
}

func NewBacklogRefreshService(
	backlog backlogReader,
	triage triageRefresher,
	configured bool,
) *BacklogRefreshService {
	return &BacklogRefreshService{backlog: backlog, triage: triage, configured: configured}
}

// Configured reports whether an OpenRouter key is set.
func (s *BacklogRefreshService) Configured() bool {
	return s.configured
}

// Refresh scores subject's new backlog items and notes the ones removed in
// their app. A subject with no history yet has nothing to score against.
func (s *BacklogRefreshService) Refresh(
	ctx context.Context,
	subject string,
	include func(appName string) bool,
) error {
	items, err := s.backlog.Owned(ctx, subject, include)
	if err != nil {
		return err
	}
	err = s.triage.RefreshVerdicts(ctx, TriageInput{
		Subject: subject, Members: []string{subject}, Items: items, Include: include,
	})
	if errors.Is(err, errNothingConsumed) {
		return nil
	}
	return err
}
