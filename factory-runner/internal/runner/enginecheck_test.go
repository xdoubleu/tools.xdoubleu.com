//nolint:exhaustruct // tests set only the fields they exercise
package runner_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func TestEnginePreflightNamesWhatIsDown(t *testing.T) {
	up := func(context.Context) error { return nil }
	ctx := context.Background()

	require.NoError(t, runner.EnginePreflight(&fakeExec{}, up)(ctx))
	require.NoError(t, runner.EnginePreflight(nil, up)(ctx), "no exec skips Colima")

	err := runner.EnginePreflight(&fakeExec{code: 1,
		out: map[string]string{"status": "level=fatal msg=\"colima is not running\"\n"}},
		up)(ctx)
	require.ErrorContains(t, err, "the Colima engine is not running")
	assert.ErrorContains(t, err, "colima is not running")

	err = runner.EnginePreflight(&fakeExec{err: errors.New("no colima")}, up)(ctx)
	require.ErrorContains(t, err, "the Colima engine is not running")
	assert.ErrorContains(t, err, "no colima")

	err = runner.EnginePreflight(&fakeExec{code: 1}, up)(ctx)
	assert.ErrorContains(t, err, "start it with `colima start`")

	err = runner.EnginePreflight(&fakeExec{}, func(context.Context) error {
		return errors.New("refused")
	})(ctx)
	require.ErrorContains(t, err, "the OpenShell gateway is down")
	assert.ErrorContains(t, err, "refused")
}
