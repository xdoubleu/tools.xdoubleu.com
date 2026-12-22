package jobloop_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

func TestAnAgentThatForgotTheOutcomeFileIsAskedOnceInTheSameSession(t *testing.T) {
	var stdins []string
	p := newPublishing(t, func(_ context.Context, spec jobloop.SandboxSpec) (int, error) {
		stdins = append(stdins, spec.Stdin)
		_, _ = fmt.Fprintln(spec.Log, `{"type":"system","session_id":"sess-9"}`)
		if len(stdins) == 1 {
			commitFile(spec.CloneDir, "agent.txt", "work")
			return 0, nil
		}
		_ = os.WriteFile(filepath.Join(spec.OutcomeDir, "outcome.md"),
			[]byte("Done"+passAll), 0o644)
		return 0, nil
	})

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, stdins, 2)
	assert.Contains(t, stdins[1], "outcome file")
	assert.NotContains(t, p.api.done()[0].outcome, "wrote no outcome file")
}

func TestANudgeFromACheckInResumesTheSessionOnceTheTurnEnds(t *testing.T) {
	var stdins []string
	var p *publishing
	p = newPublishing(t, func(_ context.Context, spec jobloop.SandboxSpec) (int, error) {
		stdins = append(stdins, spec.Stdin)
		_, _ = fmt.Fprintln(spec.Log, `{"type":"system","session_id":"sess-9"}`)
		if len(stdins) == 1 {
			commitFile(spec.CloneDir, "agent.txt", "work")
			p.api.mu.Lock()
			p.api.nudge = "Your pull request conflicts with main: resolve it."
			p.api.mu.Unlock()
			// The turn lasts until a check-in has taken the nudge.
			for i := 0; i < 500; i++ {
				p.api.mu.Lock()
				taken := p.api.nudge == ""
				p.api.mu.Unlock()
				if taken {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			return 0, nil
		}
		_ = os.WriteFile(filepath.Join(spec.OutcomeDir, "outcome.md"),
			[]byte("Done"+passAll), 0o644)
		return 0, nil
	})

	_, err := p.runner.Next(context.Background())
	require.NoError(t, err)

	require.Len(t, stdins, 2)
	assert.Contains(t, stdins[1], "conflicts with main")
	assert.NotContains(t, stdins[1], "outcome file")
	assert.True(t, p.api.done()[0].succeeded)
}
