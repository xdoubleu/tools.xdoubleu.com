package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const bundledExecutable = "/Applications/KoboGateway.app/Contents/MacOS/kobo-gateway"

func TestRestartUpdatedRelaunchesAppBundleThroughLaunchServices(t *testing.T) {
	t.Parallel()

	var launched string
	var out strings.Builder

	err := restartUpdated(
		bundledExecutable,
		&out,
		func(appDir string) error {
			launched = appDir

			return nil
		},
		func(string, []string, []string) error {
			t.Fatal("an app bundle must not syscall.Exec")

			return nil
		},
	)

	require.NoError(t, err)
	assert.Equal(t, "/Applications/KoboGateway.app", launched)
	assert.Contains(t, out.String(), "relaunching app bundle")
}

func TestRestartUpdatedReExecsBareBinary(t *testing.T) {
	t.Parallel()

	var execed string
	var argv, env []string
	var out strings.Builder

	err := restartUpdated(
		"/Users/dev/bin/kobo-gateway",
		&out,
		func(string) error {
			t.Fatal("a bare binary must not relaunch through LaunchServices")

			return nil
		},
		func(executable string, args, environ []string) error {
			execed, argv, env = executable, args, environ

			return nil
		},
	)

	require.NoError(t, err)
	assert.Equal(t, "/Users/dev/bin/kobo-gateway", execed)
	assert.Equal(t, os.Args, argv)
	assert.Equal(t, os.Environ(), env)
	assert.Contains(t, out.String(), "restarting into the new binary")
}

func TestRestartUpdatedReturnsLaunchAndExecErrors(t *testing.T) {
	t.Parallel()

	launchErr := errors.New("open failed")
	err := restartUpdated(
		bundledExecutable,
		&strings.Builder{},
		func(string) error { return launchErr },
		func(string, []string, []string) error {
			t.Fatal("must not exec after a launch error")

			return nil
		},
	)
	require.ErrorIs(t, err, launchErr)

	execErr := errors.New("exec failed")
	err = restartUpdated(
		"/Users/dev/bin/kobo-gateway",
		&strings.Builder{},
		func(string) error {
			t.Fatal("must not launch after an exec error")

			return nil
		},
		func(string, []string, []string) error { return execErr },
	)
	require.ErrorIs(t, err, execErr)
}

func TestLaunchAppBundleOpensNewInstance(t *testing.T) {
	dir := t.TempDir()
	record := filepath.Join(dir, "args")
	script := filepath.Join(dir, "open")
	require.NoError(t, os.WriteFile(script,
		[]byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$RECORD\"\n"), 0o755))
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("RECORD", record)

	require.NoError(t, launchAppBundle("/Applications/Kobo Gateway.app"))

	require.Eventually(t, func() bool {
		raw, err := os.ReadFile(record)

		return err == nil && string(raw) == "-n\n/Applications/Kobo Gateway.app\n"
	}, 2*time.Second, 10*time.Millisecond)
}
