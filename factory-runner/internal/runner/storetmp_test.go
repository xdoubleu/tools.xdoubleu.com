package runner_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func TestStaleStoreTmpPreflightRemovesOnlyOldTempDirectories(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store")
	stale := filepath.Join(store, "a-source.tmp")
	fresh := filepath.Join(store, "b-source.tmp")
	keep := filepath.Join(store, "c-source")
	for _, d := range []string{stale, fresh, keep} {
		require.NoError(t, os.MkdirAll(d, 0o700))
	}
	// An interrupted copy: a write-only file in a directory.
	f := filepath.Join(stale, "connect.go")
	require.NoError(t, os.WriteFile(f, nil, 0o200))
	require.NoError(t, os.Chmod(stale, 0o500))

	now := time.Now()
	require.NoError(t, os.Chtimes(stale, now.Add(-time.Hour), now.Add(-time.Hour)))
	err := runner.StaleStoreTmpPreflight(filepath.Dir(store),
		func() time.Time { return now })(context.Background())
	require.NoError(t, err)

	assert.NoDirExists(t, stale)
	assert.DirExists(t, fresh)
	assert.DirExists(t, keep)
}
