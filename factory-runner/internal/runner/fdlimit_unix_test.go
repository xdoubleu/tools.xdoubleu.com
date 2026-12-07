//go:build unix

package runner_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func rlimits(cur, maxLimit uint64, refuseAbove uint64) (
	func(int, *unix.Rlimit) error, func(int, *unix.Rlimit) error,
) {
	state := unix.Rlimit{Cur: cur, Max: maxLimit}
	get := func(_ int, l *unix.Rlimit) error { *l = state; return nil }
	set := func(_ int, l *unix.Rlimit) error {
		if l.Cur > refuseAbove {
			return errors.New("invalid argument")
		}
		state = *l
		return nil
	}
	return get, set
}

func TestTheFileLimitRisesToWhatWasAsked(t *testing.T) {
	get, set := rlimits(256, 1<<20, 1<<20)
	soft, hard, err := runner.RaiseFileLimitWith(65536, get, set)
	require.NoError(t, err)
	assert.EqualValues(t, 65536, soft)
	assert.EqualValues(t, 1<<20, hard)
}

func TestTheFileLimitStopsAtTheHardLimit(t *testing.T) {
	get, set := rlimits(256, 4096, 1<<20)
	soft, _, err := runner.RaiseFileLimitWith(65536, get, set)
	require.NoError(t, err)
	assert.EqualValues(t, 4096, soft)
}

func TestTheFileLimitFallsBackWhereTheOSRefusesTheTarget(t *testing.T) {
	get, set := rlimits(256, 1<<40, 10240)
	soft, _, err := runner.RaiseFileLimitWith(65536, get, set)
	require.NoError(t, err)
	assert.EqualValues(t, 10240, soft)
}

func TestAFileLimitAlreadyHighEnoughIsLeftAlone(t *testing.T) {
	get, _ := rlimits(100000, 1<<20, 0)
	soft, _, err := runner.RaiseFileLimitWith(65536, get, func(int, *unix.Rlimit) error {
		t.Fatal("must not set")
		return nil
	})
	require.NoError(t, err)
	assert.EqualValues(t, 100000, soft)
}

func TestTheFileLimitErrorsWhenNothingCanBeSet(t *testing.T) {
	get, set := rlimits(256, 1<<20, 0)
	soft, _, err := runner.RaiseFileLimitWith(65536, get, set)
	require.Error(t, err)
	assert.EqualValues(t, 256, soft)
}

func TestTheProcessFileLimitIsReadable(t *testing.T) {
	soft, hard, err := runner.FileLimit()
	require.NoError(t, err)
	assert.LessOrEqual(t, soft, hard)
}
