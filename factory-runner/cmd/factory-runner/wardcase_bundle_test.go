package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func TestLinkWardcaseInstallsAndLinksTheBundledCLI(t *testing.T) {
	e := newEnv(t)
	a, home := e.app, e.app.home
	bin := filepath.Join(home, "bin")
	old := runner.CLIDirs
	runner.CLIDirs = func(string) []string { return []string{bin} }
	t.Cleanup(func() { runner.CLIDirs = old })
	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	a.stdout, a.stderr = out, errOut

	a.linkWardcase([]byte("cli"))
	target, err := os.Readlink(filepath.Join(bin, "wardcase"))
	require.NoError(t, err)
	assert.Equal(t, runner.WardcasePath(home), target)
	assert.Contains(t, out.String(), "Command available as")
	assert.Empty(t, errOut.String())

	a.installWardcase() // a plain `go build` bundles nothing: no change
	assert.Empty(t, errOut.String())
}

func TestLinkWardcaseReportsAFailure(t *testing.T) {
	a := newEnv(t).app
	require.NoError(t, os.WriteFile(filepath.Join(a.home, ".local"), nil, 0o600))
	errOut := &bytes.Buffer{}
	a.stderr = errOut
	a.linkWardcase([]byte("cli"))
	assert.Contains(t, errOut.String(), "wardcase")
}
