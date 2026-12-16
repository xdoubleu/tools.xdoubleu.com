package taste_test

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/taste/internal/models"
	"tools.xdoubleu.com/apps/taste/internal/repositories"
	tastev1 "tools.xdoubleu.com/gen/taste/v1"
)

//nolint:exhaustruct // only what the tests read
func seedVerdicts(t *testing.T, subject string, app string) {
	t.Helper()
	repo := repositories.NewBacklogVerdictsRepository(testDB)
	at := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	require.NoError(t, repo.Save(t.Context(), []models.BacklogVerdict{
		{
			Subject: subject, Scope: models.ScopePersonal, Domain: "movies", App: app,
			ItemID: "1", Verdict: models.VerdictConsiderDropping, Reason: "slow",
			Confidence: 70, ScoredAt: at,
		},
		{
			Subject: subject, Scope: models.ScopePersonal, Domain: "books", App: "books",
			ItemID: "2", Verdict: models.VerdictUpNext, Reason: "fits", Confidence: 80,
			ScoredAt: at,
		},
	}))
	t.Cleanup(func() {
		_, err := testDB.Exec(
			context.Background(),
			"DELETE FROM taste.backlog_verdicts WHERE subject = $1", subject,
		)
		require.NoError(t, err)
	})
}

func TestBacklogVerdictRPCs(t *testing.T) {
	c := newClient(t)
	ctx := context.Background()
	seedVerdicts(t, userID, "movies")

	got, err := c.ListBacklogVerdicts(ctx, &tastev1.ListBacklogVerdictsRequest{})
	require.NoError(t, err)
	require.Len(t, got.Verdicts, 2)

	one, err := c.ListBacklogVerdicts(
		ctx, &tastev1.ListBacklogVerdictsRequest{App: "books"},
	)
	require.NoError(t, err)
	require.Len(t, one.Verdicts, 1)
	assert.Equal(t, "2", one.Verdicts[0].ItemId)
	assert.Equal(t, "up_next", one.Verdicts[0].Verdict)
	assert.Equal(t, int32(80), one.Verdicts[0].Confidence)

	_, err = c.KeepBacklogItem(ctx, &tastev1.KeepBacklogItemRequest{
		App: "movies", ItemId: "1",
	})
	require.NoError(t, err)
	got, err = c.ListBacklogVerdicts(ctx, &tastev1.ListBacklogVerdictsRequest{
		App: "movies",
	})
	require.NoError(t, err)
	require.Len(t, got.Verdicts, 1)
	assert.True(t, got.Verdicts[0].Dismissed)
	assert.Equal(t, "keep", got.Verdicts[0].Verdict)

	_, err = c.KeepBacklogItem(ctx, &tastev1.KeepBacklogItemRequest{
		App: "movies", ItemId: "missing",
	})
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestMCPListBacklogVerdicts(t *testing.T) {
	const uid = "mcp-taste-backlog-user"
	// The MCP user only has access to the taste app, so its verdict is the one
	// left; the books verdict is filtered out.
	seedVerdicts(t, uid, "taste")
	u := newMCPUser(t, uid, true)

	var out tastev1.ListBacklogVerdictsResponse
	require.NoError(t, u.call(
		"taste_list_backlog_verdicts", map[string]any{"app": "taste"}, &out,
	))
	require.Len(t, out.Verdicts, 1)
	assert.Equal(t, "slow", out.Verdicts[0].Reason)

	other := newMCPUser(t, "mcp-taste-backlog-other", true)
	var none tastev1.ListBacklogVerdictsResponse
	require.NoError(t, other.call("taste_list_backlog_verdicts", nil, &none))
	assert.Empty(t, none.Verdicts)
}
