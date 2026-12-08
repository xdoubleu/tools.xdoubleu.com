//nolint:exhaustruct // fixtures set only the fields a case needs
package local_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/runner"
	"tools.xdoubleu.com/wardkeep/runner/jobapitest"
)

func TestJobAPICommentsTheOutcomeOnTheTask(t *testing.T) {
	f, svc := jobapitest.InProcess(t)
	ref := f.Queue(t)
	job, err := f.API.ClaimJob(t.Context(), f.Token, 1, "claude_code", "")
	require.NoError(t, err)
	require.NoError(t, f.API.CompleteJob(t.Context(), f.Token, job.ID,
		runner.JobEnd{Outcome: "all done\nleftover: none"}))

	id, err := svc.Tasks.Resolve(t.Context(), ref)
	require.NoError(t, err)
	_, comments, err := svc.Tasks.Get(t.Context(), id)
	require.NoError(t, err)
	var bodies []string
	for _, c := range comments {
		bodies = append(bodies, c.Body)
	}
	assert.Contains(t, strings.Join(bodies, "\n"), "leftover: none")
}

func TestJobAPIHasNoPushToken(t *testing.T) {
	f, _ := jobapitest.InProcess(t)
	_, err := f.API.GetPushToken(t.Context(), f.Token, "x")
	require.ErrorIs(t, err, local.ErrNoPush)
}

func TestJobAPIMeetsTheTransportContract(t *testing.T) {
	jobapitest.Run(t, func(t *testing.T) jobapitest.Fixture {
		f, _ := jobapitest.InProcess(t)
		return f
	})
}

func TestHarnessNamesMapToTheBoardsHarnesses(t *testing.T) {
	assert.Equal(t, "claude_code", local.HarnessOf("HARNESS_CLAUDE_CODE"))
	assert.Equal(t, "opencode", local.HarnessOf("HARNESS_OPENCODE"))
	assert.Equal(t, "claude_code", local.HarnessOf("claude_code"))
}
