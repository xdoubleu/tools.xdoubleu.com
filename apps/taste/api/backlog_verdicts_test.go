//nolint:exhaustruct // fixtures set only the fields a test reads
package taste_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	tastedb "tools.xdoubleu.com/apps/taste/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/taste/api/internal/tastetest"
)

func TestBacklogVerdictsRepository(t *testing.T) {
	ctx := t.Context()
	repo := tastedb.NewBacklogVerdictsRepository(tastetest.DB)
	subject := "verdicts-" + t.Name()
	at := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	v := domain.BacklogVerdict{
		Subject: subject, Scope: domain.ScopePersonal, Domain: "movies",
		App: "movies", ItemID: "1", Verdict: domain.VerdictConsiderDropping,
		Reason: "never finishes slow dramas", Confidence: 70,
		ProfileHash: "h1", Dismissed: false, ScoredAt: at,
	}
	other := v
	other.ItemID = "2"
	other.Verdict = domain.VerdictUpNext
	require.NoError(t, repo.Save(ctx, []domain.BacklogVerdict{v, other}))

	got, err := repo.List(ctx, subject)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, v.Reason, got[0].Reason)
	assert.True(t, at.Equal(got[0].ScoredAt))

	ok, err := repo.Dismiss(ctx, subject, "movies", "1")
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = repo.Dismiss(ctx, subject, "movies", "missing")
	require.NoError(t, err)
	assert.False(t, ok)

	// A rescore keeps the dismissal.
	v.ProfileHash = "h2"
	require.NoError(t, repo.Save(ctx, []domain.BacklogVerdict{v}))
	got, err = repo.List(ctx, subject)
	require.NoError(t, err)
	assert.True(t, got[0].Dismissed)
	assert.Equal(t, "h2", got[0].ProfileHash)
	assert.Equal(t, domain.VerdictKeep, got[0].Verdict)

	none, err := repo.List(ctx, "nobody")
	require.NoError(t, err)
	assert.Empty(t, none)
}

func TestBacklogVerdictsRepository_RemovedAndFeedback(t *testing.T) {
	ctx := t.Context()
	repo := tastedb.NewBacklogVerdictsRepository(tastetest.DB)
	subject := "feedback-" + t.Name()
	at := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	mk := func(id, title string) domain.BacklogVerdict {
		return domain.BacklogVerdict{
			Subject: subject, Scope: domain.ScopePersonal, Domain: "movies",
			App: "movies", ItemID: id, Title: title, Verdict: domain.VerdictKeep,
			ScoredAt: at,
		}
	}
	require.NoError(t, repo.Save(ctx, []domain.BacklogVerdict{
		mk("1", "One"), mk("2", "Two"), mk("3", "Three"), mk("4", ""),
	}))
	_, err := repo.Dismiss(ctx, subject, "movies", "2")
	require.NoError(t, err)
	require.NoError(
		t,
		repo.MarkRemoved(ctx, []domain.BacklogVerdict{mk("1", ""), mk("4", "")}, at),
	)

	listed, err := repo.List(ctx, subject)
	require.NoError(t, err)
	assert.Len(t, listed, 2)

	// Untitled rows give the profile nothing to read.
	fb, err := repo.Feedback(ctx, subject, 10)
	require.NoError(t, err)
	require.Len(t, fb, 2)
	assert.NotNil(t, fb[0].RemovedAt)
	limited, err := repo.Feedback(ctx, subject, 1)
	require.NoError(t, err)
	assert.Len(t, limited, 1)

	// Saving an item again puts it back on the backlog.
	require.NoError(t, repo.Save(ctx, []domain.BacklogVerdict{mk("1", "One")}))
	listed, err = repo.List(ctx, subject)
	require.NoError(t, err)
	assert.Len(t, listed, 3)
}
