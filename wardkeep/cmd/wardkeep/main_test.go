package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// useConfigDir points the user config directory at a temp dir with the config.
func useConfigDir(t *testing.T, config string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	if config != "" {
		path := filepath.Join(dir, "wardkeep")
		if _, err := os.Stat(filepath.Join(dir, "Library")); err == nil {
			path = filepath.Join(dir, "Library", "Application Support", "wardkeep")
		}
		require.NoError(t, os.MkdirAll(path, 0o700))
		require.NoError(
			t,
			os.WriteFile(filepath.Join(path, "config.json"), []byte(config), 0o600),
		)
	}
}

func TestRunStartsWithNoConfig(t *testing.T) {
	useConfigDir(t, `{"addr":"127.0.0.1:0"}`)
	ctx, cancel := context.WithCancel(t.Context())
	out := new(syncBuffer)
	done := make(chan error, 1)
	go func() { done <- run(ctx, out) }()

	require.Eventually(t, func() bool {
		return strings.Contains(out.String(), "Wardkeep is at http://127.0.0.1:")
	}, 5*time.Second, 5*time.Millisecond)
	cancel()
	require.NoError(t, <-done)
}

func TestRunRefusesAnInvalidConfig(t *testing.T) {
	useConfigDir(t, `{`)
	require.Error(t, run(t.Context(), &bytes.Buffer{}))
}

func TestExitCodeReportsFailure(t *testing.T) {
	useConfigDir(t, `{`)
	var errOut bytes.Buffer

	assert.Equal(t, 1, exitCode(t.Context(), new(syncBuffer), &errOut))
	assert.Contains(t, errOut.String(), "wardkeep:")
}

func TestExitCodeIsZeroAfterAGracefulStop(t *testing.T) {
	useConfigDir(t, `{"addr":"127.0.0.1:0"}`)
	ctx, cancel := context.WithCancel(t.Context())
	out := new(syncBuffer)
	done := make(chan int, 1)
	go func() { done <- exitCode(ctx, out, new(syncBuffer)) }()

	require.Eventually(t, func() bool { return out.String() != "" },
		5*time.Second, 5*time.Millisecond)
	cancel()
	assert.Equal(t, 0, <-done)
}
