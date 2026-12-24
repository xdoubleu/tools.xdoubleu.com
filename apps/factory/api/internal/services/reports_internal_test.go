package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

func TestReportLimitIsPerUserAndExpires(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	s := newReportService(nil, nil)
	s.now = func() time.Time { return now }

	for range reportsPerWindow {
		assert.True(t, s.allow("a"))
	}
	assert.False(t, s.allow("a"))
	assert.True(t, s.allow("b"))

	now = now.Add(reportWindow)
	assert.True(t, s.allow("a"))
}

// noRepos is a repo store with nothing registered.
type noRepos struct{ RepoStore }

func (noRepos) List(context.Context) ([]domain.Repo, error) { return nil, nil }

func TestReportNeedsItsRepoRegistered(t *testing.T) {
	_, err := newReportService(nil, noRepos{nil}).repoID(t.Context())

	require.ErrorIs(t, err, domain.ErrInvalid)
}
