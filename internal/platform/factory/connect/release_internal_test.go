package connect

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunnerReleaseReadsThePublishedFile(t *testing.T) {
	dir := t.TempDir()
	assert.Empty(t, runnerRelease(dir))

	require.NoError(t, os.Mkdir(filepath.Join(dir, "downloads"), 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "downloads", runnerReleaseFile), []byte("abc\n"), 0o600,
	))
	assert.Equal(t, "abc", runnerRelease(dir))
}
