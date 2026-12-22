package runner_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func TestInstalledBundleFallsBackToSupportWhenApplicationsIsUnwritable(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Dir(runner.ApplicationsDir(home)), 0o755))
	require.NoError(t, os.WriteFile(runner.ApplicationsDir(home), nil, 0o600))
	assert.Equal(t, runner.SupportBundlePath(home), runner.InstalledBundlePath(home))
}
