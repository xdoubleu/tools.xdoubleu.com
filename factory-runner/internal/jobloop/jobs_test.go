package jobloop_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

func TestPhaseTimes(t *testing.T) {
	t0 := time.Unix(0, 0)
	var p jobloop.PhaseTimes
	p.AddWatch(t0, t0.Add(2*time.Minute), t0.Add(3*time.Minute))
	p.AddWatch(t0, time.Time{}, t0.Add(time.Minute))
	p.Agent = 5 * time.Second
	want := "Phase times: agent 5s, gates 0s, push/PR 0s, CI 3m0s, " +
		"merge wait 1m0s (total 10m0s)"
	if got := p.Summary(10 * time.Minute); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestPhaseTimesCountRetriesByCause(t *testing.T) {
	var p jobloop.PhaseTimes
	p.Retry("gate")
	p.Retry("gate")
	p.Retry("ci")
	assert.Equal(t, map[string]int{"gate": 2, "ci": 1}, p.Retries)
}

func TestAClaimHasABoardOnlyWithAToken(t *testing.T) {
	var job jobloop.ClaimedJob
	assert.False(t, job.HasBoard())
	job.MCPToken = "a"
	assert.True(t, job.HasBoard())
	token, err := job.BoardToken(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "a", token)
}
