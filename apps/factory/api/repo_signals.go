package factory

import (
	"context"

	"tools.xdoubleu.com/apps/factory/api/internal/services"
	"tools.xdoubleu.com/platform/api/reposignals"
)

// RepoSignals lists the registered repos' monitoring settings.
type RepoSignals struct {
	repos *services.RepoService
}

var _ reposignals.Source = (*RepoSignals)(nil)

// MonitoredRepos returns every registered repo.
func (s *RepoSignals) MonitoredRepos(ctx context.Context) ([]reposignals.Repo, error) {
	repos, err := s.repos.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]reposignals.Repo, len(repos))
	for i, r := range repos {
		out[i] = reposignals.Repo{
			Slug:              r.Owner + "/" + r.Name,
			SentryProjects:    r.SentryProjects,
			RedPRLabel:        r.RedPRLabel,
			RedPRBranchPrefix: r.RedPRBranchPrefix,
		}
	}
	return out, nil
}
