package runner_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func TestFilePressureHoldsClaimsAboveSeventyPercent(t *testing.T) {
	at := func(open uint32) func() (uint32, uint32, error) {
		return func() (uint32, uint32, error) { return open, 1000, nil }
	}

	require.NoError(t, runner.FilePressurePreflight(at(700))(context.Background()))
	err := runner.FilePressurePreflight(at(701))(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "701 of 1000 system files open (kern.maxfiles)")
	require.NoError(t, runner.FilePressurePreflight(func() (uint32, uint32, error) {
		return 0, 0, errors.New("no sysctl")
	})(context.Background()), "an unknown count holds nothing")
}

func TestPreflightsFailOnTheFirstFailingCheck(t *testing.T) {
	var ran []string
	check := func(name string, err error) func(context.Context) error {
		return func(context.Context) error {
			ran = append(ran, name)
			return err
		}
	}

	err := runner.Preflights(check("a", nil), check("b", errors.New("b")),
		check("c", nil))(context.Background())

	require.EqualError(t, err, "b")
	assert.Equal(t, []string{"a", "b"}, ran)
	require.NoError(t, runner.Preflights()(context.Background()))
}

func TestSystemFilesReadsThisMachinesCounts(t *testing.T) {
	open, limit, err := runner.SystemFiles()
	require.NoError(t, err)
	assert.LessOrEqual(t, open, limit)
}
