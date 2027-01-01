package taste_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tastehttp "tools.xdoubleu.com/apps/taste/api/inbound/http"
	tastemcp "tools.xdoubleu.com/apps/taste/api/inbound/mcp"
	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	tastedb "tools.xdoubleu.com/apps/taste/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/taste/api/internal/tastetest"
)

//nolint:exhaustruct // only what the tests read
func seedVerdicts(t *testing.T, subject string, app string) {
	t.Helper()
	repo := tastedb.NewBacklogVerdictsRepository(tastetest.DB)
	at := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	require.NoError(t, repo.Save(t.Context(), []domain.BacklogVerdict{
		{
			Subject: subject, Scope: domain.ScopePersonal, Domain: "movies", App: app,
			ItemID: "1", Verdict: domain.VerdictConsiderDropping, Reason: "slow",
			Confidence: 70, ScoredAt: at,
		},
		{
			Subject:    subject,
			Scope:      domain.ScopePersonal,
			Domain:     "books",
			App:        "books",
			ItemID:     "2",
			Verdict:    domain.VerdictUpNext,
			Reason:     "fits",
			Confidence: 80,
			ScoredAt:   at,
		},
	}))
	t.Cleanup(func() {
		_, err := tastetest.DB.Exec(
			context.Background(),
			"DELETE FROM taste.backlog_verdicts WHERE subject = $1", subject,
		)
		require.NoError(t, err)
	})
}

func TestBacklogVerdictRPCs(t *testing.T) {
	c := newTestClient(t)
	seedVerdicts(t, tastetest.UserID, "movies")

	got := readAPI[[]tastehttp.Verdict](c, "/backlog")
	require.Len(t, got, 2)

	assert.Equal(
		t, http.StatusNoContent,
		c.status(http.MethodPut, "/backlog/movies/1/kept", nil),
	)
	got = readAPI[[]tastehttp.Verdict](c, "/backlog")
	require.Len(t, got, 2)
	for _, v := range got {
		if v.App == "movies" {
			assert.True(t, v.Kept)
			assert.Equal(t, "keep", v.Verdict)
		}
	}

	assert.Equal(
		t, http.StatusNotFound,
		c.status(http.MethodPut, "/backlog/movies/missing/kept", nil),
	)
}

func TestMCPListBacklogVerdicts(t *testing.T) {
	const uid = "mcp-taste-backlog-user"
	// The MCP user only has access to the taste app, so its verdict is the one
	// left; the books verdict is filtered out.
	seedVerdicts(t, uid, "taste")
	u := tastetest.NewMCPUser(t, uid, true)

	var out tastemcp.ListBacklogVerdictsResponse
	require.NoError(t, u.Call(
		"taste_list_backlog_verdicts", map[string]any{"app": "taste"}, &out,
	))
	require.Len(t, out.Verdicts, 1)
	assert.Equal(t, "slow", out.Verdicts[0].Reason)

	other := tastetest.NewMCPUser(t, "mcp-taste-backlog-other", true)
	var none tastemcp.ListBacklogVerdictsResponse
	require.NoError(t, other.Call("taste_list_backlog_verdicts", nil, &none))
	assert.Empty(t, none.Verdicts)
}
