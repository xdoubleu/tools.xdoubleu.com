package runnercli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWardcaseIsLinkedToTheRunnerBinary(t *testing.T) {
	home := t.TempDir()
	out := &bytes.Buffer{}
	a := &app{home: home, stdout: out, stderr: out} //nolint:exhaustruct // only these

	a.linkWardcase("/x/factory-runner")

	target, err := os.Readlink(filepath.Join(home, "bin", "wardcase"))
	require.NoError(t, err)
	assert.Equal(t, "/x/factory-runner", target)
}

func TestAWardcaseThatCannotBeLinkedIsReported(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(home, "bin"), nil, 0o600))
	errOut := &bytes.Buffer{}
	a := &app{home: home, stderr: errOut} //nolint:exhaustruct // only these

	a.linkWardcase("/x/factory-runner")

	assert.Contains(t, errOut.String(), "link the wardcase command")
}
