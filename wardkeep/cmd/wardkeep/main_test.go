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

	assert.Equal(t, 1, exitCode(t.Context(), nil, new(syncBuffer), &errOut))
	assert.Contains(t, errOut.String(), "wardkeep:")
}

func TestExitCodeIsZeroAfterAGracefulStop(t *testing.T) {
	useConfigDir(t, `{"addr":"127.0.0.1:0"}`)
	ctx, cancel := context.WithCancel(t.Context())
	out := new(syncBuffer)
	done := make(chan int, 1)
	go func() { done <- exitCode(ctx, nil, out, new(syncBuffer)) }()

	require.Eventually(t, func() bool { return out.String() != "" },
		5*time.Second, 5*time.Millisecond)
	cancel()
	assert.Equal(t, 0, <-done)
}

func TestUnknownArgumentsAreRefused(t *testing.T) {
	var errOut syncBuffer
	assert.Equal(t, 1,
		exitCode(t.Context(), []string{"frobnicate"}, new(syncBuffer), &errOut))
	assert.Contains(t, errOut.String(), "unknown arguments")
}

func TestUninstallRemovesTheLaunchAgent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	plist := filepath.Join(home, "Library", "LaunchAgents", "com.xdoubleu.wardkeep.plist")
	require.NoError(t, os.MkdirAll(filepath.Dir(plist), 0o700))
	require.NoError(t, os.WriteFile(plist, []byte("x"), 0o600))
	out := new(syncBuffer)
	assert.Equal(t, 0, exitCode(t.Context(), []string{"uninstall"}, out, new(syncBuffer)))
	assert.Contains(t, out.String(), "no longer starts")
	assert.NoFileExists(t, plist)
}

func TestInstallWritesTheLaunchAgent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	var errOut syncBuffer
	// launchctl does not exist here, so the start fails; the plist is written.
	assert.Equal(t, 1,
		exitCode(t.Context(), []string{"install"}, new(syncBuffer), &errOut))
	assert.Contains(t, errOut.String(), "launchctl")
	assert.FileExists(t,
		filepath.Join(home, "Library", "LaunchAgents", "com.xdoubleu.wardkeep.plist"))
}

func TestInstallStartsTheLaunchAgent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "launchctl"),
		[]byte("#!/bin/sh\nexit 0\n"), 0o700))
	t.Setenv("PATH", bin)
	out := new(syncBuffer)
	assert.Equal(t, 0, exitCode(t.Context(), []string{"install"}, out, new(syncBuffer)))
	assert.Contains(t, out.String(), "starts at login")
}
